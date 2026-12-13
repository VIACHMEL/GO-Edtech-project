"""User journeys recovered from the December shell audit."""
from datetime import datetime, timezone
from unittest.mock import patch

from django.test import SimpleTestCase
from django.utils.timezone import override

import backend_client
from overview_ui import schedule


class ShellAuditTests(SimpleTestCase):
    def test_public_paths_require_an_explicit_role(self):
        homepage = self.client.get("/")
        for copy in ("Меня пригласил преподаватель", "Я новый преподаватель", "Пример задания"):
            self.assertContains(homepage, copy)
        self.assertContains(homepage, 'href="/register/?role=teacher"')
        self.assertContains(homepage, 'href="/login/?invite=1"')
        self.assertNotContains(self.client.get("/register/"), " checked")
        teacher = self.client.get("/register/?role=teacher")
        self.assertContains(teacher, 'value="teacher" checked')
        with patch("backend_client.get_json") as api:
            response = self.client.post("/register/", {"name": "Анна", "email": "anna@example.test"})
            self.assertContains(response, "Выберите роль", status_code=400)
            self.assertContains(response, 'value="Анна"', status_code=400)
            api.assert_not_called()

    @patch("pages.LANDING_REVIEWS", ())
    def test_sample_reviews_are_only_shown_in_opt_in_local_preview(self):
        for debug, preview in ((False, False), (False, True), (True, False)):
            with self.settings(DEBUG=debug, LANDING_REVIEW_PREVIEW=preview):
                self.assertNotContains(self.client.get("/"), 'class="review-quote"')
        with self.settings(DEBUG=True, LANDING_REVIEW_PREVIEW=True):
            self.assertContains(self.client.get("/"), "Пример отзыва")
            with patch("pages.LANDING_REVIEWS", ({"name": "Анна", "quote": "Удобно."},)):
                page = self.client.get("/")
                self.assertContains(page, "Удобно.")
                self.assertNotContains(page, "Пример отзыва")

    @patch("backend_client.get_json")
    def test_only_authenticated_invitee_reaches_code(self, api):
        invitation = "/login/?invite=1"
        self.assertContains(self.client.get(invitation), "код приглашения")
        api.assert_not_called()
        api.side_effect = [{"token": "fake"}, {"role": "student"}]
        target = self.client.post(invitation, {"email": "anna", "password": "test"})
        self.assertRedirects(target, "/student/?invite=1#student-invite", fetch_redirect_response=False)
        api.side_effect = [{"role": "student"}]
        self.assertRedirects(self.client.get(invitation), "/student/?invite=1#student-invite", fetch_redirect_response=False)

    @override(timezone.utc)
    @patch("overview_ui.available")
    def test_dashboard_orders_rooms_and_counts_finished_lessons(self, available):
        def lesson(pk, day, hour):
            return {"id": pk, "title": "Урок", "individual": False, "group_id": 11,
                    "start_at": f"2026-12-{day}T{hour}:00Z", "end_at": f"2026-12-{day}T{hour}:55Z"}
        available.return_value = [lesson(1, "12", "10"), lesson(2, "11", "11"), lesson(3, "11", "14")]
        items, count = schedule("teacher", "demo", datetime(2026, 12, 11, 12, tzinfo=timezone.utc))
        self.assertEqual(count, 2)
        self.assertEqual([i["id"] for i in items], [3, 1])
        self.assertTrue(all("/lessons/" in item["url"] for item in items))

    @patch("backend_client.get_json")
    def test_password_failure_is_associated_with_its_field(self, api):
        api.side_effect = [{"role": "student"}, backend_client.BackendError(403, "Текущий пароль указан неверно"), {}]
        response = self.client.post("/settings/?section=security", {"action": "password", "current_password": "wrong", "new_password": "abcdefgh"})
        self.assertContains(response, 'aria-describedby="current-password-error"', status_code=403)
        self.assertContains(response, 'id="current-password-error"', status_code=403)
        self.assertNotContains(response, 'value="wrong"', status_code=403)

    @patch("backend_client.get_json")
    def test_login_saving_and_optional_username_are_explained(self, api):
        api.side_effect = [{"role": "teacher"}, {"username": "anna"}]
        page = self.client.get("/settings/?section=profile&saved=username")
        self.assertContains(page, "Логин сохранён")
        self.assertContains(page, "Логин необязателен")
        self.assertNotContains(page, "Имя сохранено")

    @patch("backend_client.get_json")
    def test_registration_signin_fallback_keeps_the_invite_and_posts_to_login(self, api):
        api.side_effect = [{"role": "student"}, backend_client.BackendError(503, "test")]
        page = self.client.post("/register/?invite=1", {"role": "student", "name": "Анна", "email": "anna@example.test", "password": "abcdefgh"})
        self.assertContains(page, 'action="/login/?invite=1"', status_code=503)
        self.assertContains(page, 'value="anna@example.test"', status_code=503)

    @patch("backend_client.get_json")
    def test_notifications_show_disconnected_connected_and_outage_states(self, api):
        for config, expected in (({"enabled": True}, "Не подключён"), ({"enabled": False}, "Бот пока не настроен"), (backend_client.BackendError(503, "test"), "Не удалось проверить подключение")):
            api.side_effect = [{"role": "student"}, {"telegram_linked": False}, config]
            self.assertContains(self.client.get("/settings/?section=notifications"), expected)
        api.side_effect = [{"role": "student"}, {"telegram_linked": True, "telegram_username": "demo"}]
        self.assertContains(self.client.get("/settings/?section=notifications"), "Подключён: @demo")
