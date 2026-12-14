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
    def __init__(self, lesson_id=29):
        self.lesson_id = lesson_id
        self.texts = {31: "", 32: "", 33: ""}
        self.revisions = dict.fromkeys(self.texts, 0)
        self.writes = []
        self.fail_next = False
        self.results = {}
        self.revoked = False

    def serve(self, route, teacher):
        path = urlsplit(route.request.url).path
        if path == "/solve/":
            variant = {
                "id": 13, "lesson_id": self.lesson_id, "title": "Урок", "can_answer": not teacher, "is_teacher": teacher,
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
            if self.revoked:
                return route.fulfill(status=403, json={"error": "access revoked"})
            return route.fulfill(json={"answers": [{"id": item, "text": text, "photo_urls": [],
                "expected": "42" if item != 33 else "", "maximum": "2", "score": None,
                "verdict": ("correct" if text == "42" else "incorrect") if text and item != 33 else None,
                **self.results.get(item, {})}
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
    summary = teacher.locator("#lesson-summary")
    expect(student.locator("#lesson-summary, #lesson-expected, [data-live-url]")).to_have_count(0)
    expect(teacher.locator("textarea#solve-answer")).to_have_count(0)
    expect(summary).to_be_visible()
    expect(teacher.locator("#lesson-expected")).to_have_text("42")
    expect(teacher.locator("#lesson-score")).to_have_text("— из 2")
    answer.fill("42")
    student.locator("#solve-next").click()
    expect(chips.nth(0)).to_have_attribute("data-verdict", "correct")
    expect(chips.nth(0)).to_have_accessible_name("1 Верный ответ")
    expect(teacher.locator("#lesson-score")).to_have_text("2 из 2")
    expect(teacher.locator("#lesson-score-label")).to_have_text("Предварительно")
    expect(teacher.locator("#lesson-response")).to_have_text("42")
    answer.fill("wrong")
    fixture.fail_next = True
    student_chips.nth(2).click()
    expect(student_chips.nth(1)).to_have_attribute("aria-current", "step")
    expect(answer).to_have_value("wrong")
    expect(student.locator("#solve-status")).to_have_attribute("data-tone", "error")
    student_chips.nth(2).click()
    expect(chips.nth(1)).to_have_attribute("data-verdict", "incorrect")
    chips.nth(1).click()
    expect(teacher.locator("#lesson-response")).to_have_text("wrong")
    expect(teacher.locator("#lesson-score")).to_have_text("0 из 2")
    expect(teacher.locator("#lesson-score")).to_have_attribute("data-mark", "incorrect")
    for theme in ("amber", "cobalt", "midnight", "graphite"):
        teacher.evaluate("(theme) => document.documentElement.dataset.theme = theme", theme)
        fills = chips.evaluate_all("(nodes) => nodes.map(n => getComputedStyle(n).backgroundColor)")
        assert len(set(fills)) == 3, (theme, fills)
    # Manual-only, then answer edited, then cleared.
    answer.fill("proof")
    student.locator("#solve-previous").click()
    expect(chips.nth(2)).to_have_accessible_name("3 Ответ сохранён")
    chips.nth(2).click()
    expect(teacher.locator("#lesson-expected")).to_have_text("Не задан")
    expect(teacher.locator("#lesson-score")).to_have_text("— из 2")
    expect(teacher.locator("#lesson-score-label")).to_have_text("Нужна проверка")
    fixture.results[33] = {"score": "0,5", "photo_urls": ["/photo.png"]}
    expect(teacher.locator("#lesson-score")).to_have_text("0,5 из 2")
    expect(teacher.locator("#lesson-score")).to_have_attribute("data-mark", "partial")
    expect(teacher.locator("#lesson-score-label")).to_have_text("Балл")
    expect(teacher.get_by_role("link", name="Фото решения 1")).to_be_visible()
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
    fixture.results[33] = {"expected": "A / Б / В" * 400, "text": "<script>unsafe()</script>" * 200}
    expect(teacher.locator("#lesson-expected")).to_have_text(fixture.results[33]["expected"])
    expect(teacher.locator("#lesson-response script")).to_have_count(0)
    for width in (1366, 861, 390, 320):
        teacher.set_viewport_size({"width": width, "height": 768})
        if width == 390:
            teacher.locator('[data-solve-mode="answer"]').click()
        expect(summary).to_be_visible()
        assert teacher.evaluate("document.documentElement.scrollWidth <= innerWidth + 1")
    fixture.revoked = True
    expect(teacher.locator("#solve-status")).to_contain_text("Доступ")
    expect(teacher.locator("#lesson-expected")).not_to_contain_text("A / Б / В")
    expect(teacher.locator("[data-verdict]")).to_have_count(0)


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


def homework_autosave(browser):
    fixture = Lesson(lesson_id=None)
    page = browser.new_page()
    page.route(ORIGIN + "/**", lambda route: fixture.serve(route, False))
    page.goto(ORIGIN + "/solve/?attempt=13")
    expect(page.locator("#solve-save")).to_have_count(0)
    answer = page.locator("#solve-answer")
    answer.fill("12")
    expect(page.locator("#solve-status")).to_have_attribute("data-tone", "saved")
    page.reload()
    expect(answer).to_have_value("12")
    fixture.fail_next = True
    answer.fill("34")
    expect(page.locator("#solve-status")).to_have_attribute("data-tone", "error")
    expect(answer).to_have_value("34")
    page.locator("#solve-next").click()
    expect(page.locator('[data-task-index="1"]')).to_have_attribute("aria-current", "step")
    assert fixture.texts[31] == "34" and fixture.revisions[31] == 2
    answer.fill("56")
    page.locator("#solve-previous").click()
    expect(answer).to_have_value("34")
    assert fixture.texts[32] == "56"
    page.close()


if __name__ == "__main__":
    with sync_playwright() as pw:
        browser = pw.chromium.launch(executable_path=os.getenv("BROWSER_EXECUTABLE"))
        run(browser)
        compact_error(browser)
        homework_autosave(browser)
        print("PASS: live lesson navigation, role isolation, retry, edit, clear, submit, homework autosave")
