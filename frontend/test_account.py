from unittest.mock import patch

from django.test import SimpleTestCase, override_settings

import backend_client as backend


class AccountPagesTests(SimpleTestCase):
    def test_telegram_login_page_is_gone(self):
        self.assertEqual(self.client.get("/login/telegram/").status_code, 404)
        self.assertNotContains(self.client.get("/login/"), "Войти через Telegram")

    @patch("backend_client.get_json")
    def test_telegram_notifications_open_bot_without_widget(self, api):
        self.client.cookies["go_session"] = "student-session"
        api.side_effect = [
            {"role": "student"},
            {"url": "https://t.me/fixture_bot?start=fixture"},
            {"telegram_linked": False},
            {"enabled": True},
        ]
        response = self.client.post("/settings/?section=notifications", {"action": "telegram-link"})
        self.assertContains(response, "https://t.me/fixture_bot?start=fixture")
        self.assertNotContains(response, "telegram-widget")
        api.assert_any_call("/api/v1/me/telegram", "student-session", "POST")

    @patch("backend_client.get_json")
    def test_password_recovery_is_hidden_and_old_links_redirect(self, api):
        self.assertNotContains(self.client.get("/login/"), "Сбросить пароль")
        for route in ("/login/help/", "/reset-password/?token=old"):
            self.assertRedirects(self.client.get(route), "/login/", fetch_redirect_response=False)
            self.assertRedirects(self.client.post(route), "/login/", fetch_redirect_response=False)
        api.assert_not_called()

    @override_settings(PASSWORD_RECOVERY_ENABLED=True)
    @patch("backend_client.get_json")
    def test_recovery_preserves_delivery_error_and_keeps_tokens_out_of_referer(self, api):
        api.side_effect = backend.BackendError(503, "Восстановление по email сейчас недоступно")
        request = self.client.post("/login/help/", {"email": "anna@example.test"})
        self.assertContains(request, "Восстановление по email сейчас недоступно", status_code=503)
        self.assertEqual(request["Referrer-Policy"], "strict-origin")
        api.assert_called_once_with("/api/v1/auth/password/reset/request", method="POST", data={"email": "anna@example.test"})
        reset = self.client.get("/reset-password/?token=sample-reset")
        self.assertEqual(reset["Referrer-Policy"], "strict-origin")
        self.assertEqual(reset["Cache-Control"], "no-store")
        self.assertContains(reset, '<form method="post" class="auth-form" action="/reset-password/">')
        reset = self.client.get("/reset-password/")
        self.assertContains(reset, 'data-reset-from-fragment hidden')
        self.assertEqual(reset["Referrer-Policy"], "strict-origin")

    @patch("backend_client.get_json")
    def test_changing_password_rotates_browser_session(self, api):
        self.client.cookies["go_session"] = "old-session"
        api.side_effect = [{"role": "teacher"}, {"token": "fresh-session"}]
        response = self.client.post("/settings/?section=security", {
            "action": "password", "current_password": "old-password", "new_password": "new-password",
        })
        api.assert_any_call("/api/v1/me/password", "old-session", "POST", {
            "current_password": "old-password", "new_password": "new-password",
        })
        self.assertRedirects(response, "/settings/?section=security&saved=1", fetch_redirect_response=False)
        self.assertEqual(response.cookies["go_session"].value, "fresh-session")
