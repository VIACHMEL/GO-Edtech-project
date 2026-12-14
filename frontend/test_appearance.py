from types import SimpleNamespace
from unittest.mock import patch

from django.test import SimpleTestCase, override_settings


@override_settings(ALLOWED_HOSTS=["testserver"])
class AppearanceTests(SimpleTestCase):
    def assert_lentium_brand(self, response):
        self.assertContains(response, "Lentium")
        self.assertContains(response, 'href="/static/lentium-mark.png"')
        self.assertContains(response, 'src="/static/lentium-mark.png"')

    def test_public_pages_use_lentium_logo_and_icon(self):
        for path in ("/", "/login/", "/register/", "/admin/login/"):
            with self.subTest(path=path):
                self.assert_lentium_brand(self.client.get(path))

    def assert_theme_picker(self, response):
        self.assertContains(response, 'data-theme-picker')
        self.assertContains(response, '<option value="cobalt">Кобальт</option>', html=True)
        self.assertContains(response, '<option value="amber">Янтарь</option>', html=True)
        self.assertContains(response, '<option value="midnight">Полночь</option>', html=True)
        self.assertContains(response, '<option value="graphite">Графит</option>', html=True)

    def test_account_appearance_offers_site_font_and_graphite_theme(self):
        with patch("backend_client.get_json", return_value={"id": 4, "role": "teacher", "name": "Лев"}):
            response = self.client.get("/settings/?section=appearance")
        self.assertContains(response, 'data-theme-choice="graphite"')
        self.assertContains(response, 'data-font-picker')
        for name in ("default", "arial", "georgia"):
            self.assertContains(response, f'value="{name}"')

    def test_appearance_is_available_in_cabinet_and_on_login(self):
        self.assert_theme_picker(self.client.get("/login/"))
        with patch("backend_client.get_json", side_effect=[{"id": 4, "role": "teacher", "name": "Лев"},
                                                           {"total": 0}, [], {"pending": 0, "activity": []}]):
            self.assert_theme_picker(self.client.get("/teacher/"))

    def test_solve_has_one_answer_field_shared_by_both_views(self):
        attempt = {"id": 12, "title": "Тренировка", "can_answer": True, "tasks": [
            {"id": 3, "title": "Граф", "prompt": "Исходное условие",
             "board": {"id": 1, "ws_path": "/ws/boards/1"}},
        ]}
        with (patch("backend_client.get_json", side_effect=[attempt, []]),
              patch("pages.finders.find", return_value="bundle"),
              patch("pages.stat", return_value=SimpleNamespace(st_mtime_ns=12345))):
            response = self.client.get("/solve/?attempt=12")
        self.assert_theme_picker(response)
        self.assertContains(response, "<title>Тренировка · Lentium</title>")
        self.assertContains(response, 'href="/static/lentium-mark.png"')
        self.assertContains(response, 'id="solve-answer"', count=1)
        self.assertContains(response, 'aria-controls="solve-reader solve-board-panel"')
        self.assertContains(response, "Исходное условие")
        self.assertContains(response, '/static/solve-board/dist/solve-board.js?v=12345')
        self.assertEqual(response["Cache-Control"], "no-store")

    def test_cabinet_overview_offers_actual_actions_for_each_role(self):
        for role, action, href in (
            ("teacher", "Собрать вариант вручную", "/teacher/builder/"),
            ("student", "Все работы", "/student/assignments/"),
        ):
            with self.subTest(role=role):
                def api(route, *_args):
                    if route == "/api/v1/me":
                        return {"id": 4, "role": role, "name": "Лев"}
                    if route == "/api/v1/student/assignments" or "/lessons?" in route:
                        return []
                    if route == "/api/v1/results/summary":
                        return {"summary": {}}
                    if route == "/api/v1/teacher/overview":
                        return {"pending": 0, "activity": []}
                    return {"total": 0}

                with patch("backend_client.get_json", side_effect=api):
                    response = self.client.get(f"/{role}/")
                self.assert_lentium_brand(response)
                self.assertContains(response, f'href="{href}"')
                self.assertContains(response, action)
                self.assertContains(response, 'aria-current="page"', count=2)
