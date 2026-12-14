from unittest.mock import patch

from django.test import SimpleTestCase, override_settings

import backend_client as backend


class AccountPagesTests(SimpleTestCase):
    @patch("backend_client.get_json")
    def test_bot_login_is_browser_bound_and_rotates_session(self, api):
        self.assertContains(self.client.get("/login/"), "Войти через Telegram")
        ticket = "T" * 48
        secret = "1" * 64
        url = f"https://t.me/fixture_bot?start=signin_{ticket}"
        api.return_value = {"ticket": ticket, "browser_secret": secret, "url": url, "label": "AA-0123"}
        started = self.client.post("/login/telegram/", {"action": "start"}, HTTP_ACCEPT="application/json")
        self.assertEqual(started.json()["url"], url)
        self.assertNotContains(started, secret)
        cookie = started.cookies["edtech_tg_login"]
        self.assertTrue(cookie["httponly"])
        self.assertEqual(cookie["samesite"], "Strict")
        self.assertEqual(cookie["path"], "/login/telegram/")
        api.return_value = {"ticket": ticket, "state": "pending", "url": url, "label": "AA-0123"}
        waiting = self.client.get(started.json()["wait_url"])
        self.assertContains(waiting, "AA-0123")
        self.assertNotContains(waiting, secret)
        self.assertEqual(waiting["Cache-Control"], "no-store")
        api.assert_called_with("/api/v1/auth/telegram/status", method="POST",
                               data={"ticket": ticket, "browser_secret": secret, "finish": False})
        api.return_value = {"token": "new-session", "role": "teacher"}
        checked = self.client.post("/login/telegram/", {"action": "check", "ticket": ticket})
        self.assertRedirects(checked, "/teacher/", fetch_redirect_response=False)
        self.assertEqual(checked.cookies["go_session"].value, "new-session")
        self.assertTrue(checked.cookies["go_session"]["httponly"])
        self.assertEqual(checked.cookies["edtech_tg_login"]["max-age"], 0)

    @patch("backend_client.get_json")
    def test_bot_login_cannot_finish_without_original_browser_cookie(self, api):
        result = self.client.post("/login/telegram/", {"action": "check", "ticket": "T"*48, "browser_secret": "from-form"})
        self.assertContains(result, "Начать", status_code=400)
        self.assertNotIn("go_session", result.cookies)
        api.assert_not_called()

    @patch("backend_client.get_json")
    def test_bot_login_start_requires_csrf(self, api):
        from django.test import Client
        protected = Client(enforce_csrf_checks=True)
        self.assertEqual(protected.post("/login/telegram/", {"action": "start"}).status_code, 403)
        api.assert_not_called()

    @patch("backend_client.get_json")
    def test_linked_telegram_needs_explicit_lentium_password_until_enabled(self, api):
        for enabled in (False, True):
            api.side_effect = [{"role": "teacher"}, {"telegram_linked": True, "telegram_login_enabled": enabled}]
            page = self.client.get("/settings/?section=security")
            if enabled:
                self.assertNotContains(page, 'id="tg-password"')
                self.assertContains(page, "Отключить вход через Telegram")
            else:
                self.assertContains(page, "один раз введите текущий пароль от Lentium")
                self.assertContains(page, 'id="tg-password" aria-describedby="tg-help"')

    @patch("backend_client.get_json")
    def test_setting_requires_explicit_account_owner_action(self, api):
        self.client.cookies["go_session"] = "student-session"
        api.side_effect = [{"role": "student"}, {"token": "rotated"}]
        result = self.client.post("/settings/?section=security", {"action": "telegram-login-setting",
                                  "enabled": "yes", "current_password": "fixture-password"})
        self.assertEqual(result.status_code, 302)
        self.assertEqual(result.cookies["go_session"].value, "rotated")
        api.assert_any_call("/api/v1/me/telegram/login-setting", "student-session", "POST",
                            {"enabled": True, "password": "fixture-password"})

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
        self.assertRedirects(response, "/settings/?section=security&saved=password", fetch_redirect_response=False)
        self.assertEqual(response.cookies["go_session"].value, "fresh-session")
