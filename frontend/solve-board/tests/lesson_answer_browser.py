"""Exercise the actual solve template/JS with controlled save failures and live polls.

Run using a Python environment with Django and Playwright installed.
Set BROWSER_EXECUTABLE for a system Chromium instead of the bundled browser.
"""
import mimetypes
import os
import sys
from pathlib import Path
from urllib.parse import urlsplit

from playwright.sync_api import expect, sync_playwright

FRONTEND = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(FRONTEND))
os.environ.setdefault("DJANGO_SETTINGS_MODULE", "config.settings")
import django
django.setup()
from django.template.loader import render_to_string

ORIGIN = "http://127.0.0.1:8089"


class Lesson:
    def __init__(self):
        self.texts = {31: "", 32: "", 33: ""}
        self.revisions = dict.fromkeys(self.texts, 0)
        self.writes = []
        self.fail_next = False

    def serve(self, route, teacher):
        path = urlsplit(route.request.url).path
        if path == "/solve/":
            variant = {
                "id": 13, "lesson_id": 29, "title": "Урок", "can_answer": not teacher, "is_teacher": teacher,
                "tasks": [{"id": item, "title": str(item), "answer_text": text, "answer_revision": self.revisions[item]}
                          for item, text in self.texts.items()],
            }
            return route.fulfill(content_type="text/html; charset=utf-8", body=render_to_string(
                "solve.html", {"variant": variant, "csrf_token": "fixture"}))
        if path.startswith("/static/"):
            static = FRONTEND / path.lstrip("/")
            if static.is_file():
                return route.fulfill(path=static, content_type=mimetypes.guess_type(static)[0] or "application/octet-stream")
        if path.startswith("/teacher/"):
            assert teacher, "student fetched teacher data"
            return route.fulfill(json={"answers": [{"id": item, "text": text, "photo_urls": [],
                "verdict": ("correct" if text == "42" else "incorrect") if text and item != 33 else None}
                for item, text in self.texts.items()]})
        if path.startswith("/solve/attempt/13/answer/"):
            assert not teacher
            item = int(path.rstrip("/").rsplit("/", 1)[1])
            payload = route.request.post_data_json
            if self.fail_next:
                self.fail_next = False
                return route.fulfill(status=503, json={"error": "offline"})
            assert self.revisions[item] == payload["expected_revision"]
            self.texts[item] = payload["text"]
            self.revisions[item] += 1
            self.writes.append(item)
            return route.fulfill(json={"answer_revision": self.revisions[item]})
        if path == "/solve/attempt/13/submit/":
            self.writes.append("submit")
            return route.fulfill(json={})
        return route.fulfill(body="")


def run(browser):
    fixture = Lesson()
    student, teacher = browser.new_page(), browser.new_page()
    student.route(ORIGIN + "/**", lambda route: fixture.serve(route, False))
    teacher.route(ORIGIN + "/**", lambda route: fixture.serve(route, True))
    for page in [student, teacher]:
        page.goto(ORIGIN + "/solve/?attempt=13")
    answer = student.locator("#solve-answer")
    chips = teacher.locator("[data-task-index]")
    student_chips = student.locator("[data-task-index]")
    answer.fill("42")
    student.locator("#solve-next").click()
    expect(chips.nth(0)).to_have_attribute("data-verdict", "correct")
    expect(chips.nth(0)).to_have_accessible_name("1 Верный ответ")
    answer.fill("wrong")
    fixture.fail_next = True
    student_chips.nth(2).click()
    expect(student_chips.nth(1)).to_have_attribute("aria-current", "step")
    expect(answer).to_have_value("wrong")
    expect(student.locator("#solve-status")).to_have_attribute("data-tone", "error")
    student_chips.nth(2).click()
    expect(chips.nth(1)).to_have_attribute("data-verdict", "incorrect")
    for theme in ("amber", "cobalt", "midnight", "graphite"):
        teacher.evaluate("(theme) => document.documentElement.dataset.theme = theme", theme)
        fills = chips.evaluate_all("(nodes) => nodes.map(n => getComputedStyle(n).backgroundColor)")
        assert len(set(fills)) == 3, (theme, fills)
    # Manual-only, then answer edited, then cleared.
    answer.fill("proof")
    student.locator("#solve-previous").click()
    expect(chips.nth(2)).to_have_accessible_name("3 Ответ сохранён")
    answer.fill("42")
    student_chips.nth(0).click()
    expect(chips.nth(1)).to_have_attribute("data-verdict", "correct")
    answer.fill("")
    student_chips.nth(2).click()
    expect(chips.nth(0)).to_have_accessible_name("1 Не отвечено")
    expect(teacher.locator('[data-task-index="0"][data-verdict]')).to_have_count(0)
    expect(student.locator("[data-verdict], #solve-save")).to_have_count(0)
    answer.fill("final proof")
    student.locator("#solve-next").click()
    student.locator("#solve-confirm").click()
    expect(student).to_have_url(ORIGIN + "/student/lessons/29/")
    assert fixture.writes == [31, 32, 33, 32, 31, 33, "submit"]


def compact_error(browser):
    fixture = Lesson()
    student = browser.new_page(viewport={"width": 390, "height": 844})
    student.route(ORIGIN + "/**", lambda route: fixture.serve(route, False))
    student.goto(ORIGIN + "/solve/?attempt=13")
    student.locator('[data-solve-mode="answer"]').click()
    student.locator("#solve-answer").fill("draft")
    student.locator('[data-solve-mode="reader"]').click()
    fixture.fail_next = True
    student.locator('[data-task-index="1"]').click()
    expect(student.locator("#solve-answer")).to_be_focused()
    expect(student.locator("#solve-status")).to_be_visible()
    expect(student.locator("#solve-answer")).to_have_value("draft")
    student.locator("#solve-next").click()
    expect(student.locator('[data-task-index="1"]')).to_have_attribute("aria-current", "step")
    assert fixture.texts[31] == "draft"


if __name__ == "__main__":
    with sync_playwright() as pw:
        browser = pw.chromium.launch(executable_path=os.getenv("BROWSER_EXECUTABLE"))
        run(browser)
        compact_error(browser)
        print("PASS: live lesson navigation, role isolation, retry, edit, clear, submit")
