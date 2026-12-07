import json
from unittest.mock import patch

from django.test import Client, SimpleTestCase

import backend_client as backend


class AccountPagesTests(SimpleTestCase):
    @patch("backend_client.get_json")
    def test_telegram_login_posts_signed_payload_and_sets_existing_session_cookie(self, api):
        proof = {"id": 42, "first_name": "Анна", "auth_date": 1, "hash": "signed-proof"}
        api.side_effect = [{"token": "go-session"}, {"role": "student"}]
        response = self.client.post("/login/telegram/", {"telegram": json.dumps(proof)})
        self.assertRedirects(response, "/student/", fetch_redirect_response=False)
        api.assert_any_call("/api/v1/auth/telegram", method="POST", data=proof)
        self.assertEqual(response.cookies["go_session"].value, "go-session")
        self.assertTrue(response.cookies["go_session"]["httponly"])
        self.assertEqual(response["Cache-Control"], "no-store")

    @patch("backend_client.get_json")
    def test_telegram_callback_requires_csrf(self, api):
        client = Client(enforce_csrf_checks=True)
        response = client.post("/login/telegram/", {"telegram": "{}"})
        self.assertEqual(response.status_code, 403)
        api.assert_not_called()

    @patch("backend_client.get_json")
    def test_account_forms_keep_same_origin_on_browser_post(self, api):
        api.side_effect = [
            {"enabled": True, "bot_username": "fixture_bot"},
            {"role": "student"}, {"telegram_linked": True},
        ]
        self.client.cookies["go_session"] = "fixture-session"
        for path in ("/login/telegram/", "/settings/?section=security"):
            response = self.client.get(path)
            self.assertEqual(response.status_code, 200)
            self.assertEqual(response["Referrer-Policy"], "same-origin")
            self.assertEqual(response["Cache-Control"], "no-store")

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
