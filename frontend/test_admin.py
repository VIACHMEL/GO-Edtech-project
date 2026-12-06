from unittest.mock import patch

from django.test import Client, SimpleTestCase

from backend_client import BackendError


class AdminCabinetTests(SimpleTestCase):
    @patch("admin_ui.backend.get_json")
    def test_action_requires_csrf_before_contacting_go(self, api):
        client = Client(enforce_csrf_checks=True)
        client.cookies["go_admin_session"] = "admin"
        self.assertEqual(client.post("/admin/users/7/actions/", {"action": "freeze"}).status_code, 403)
        self.assertEqual(client.get("/admin/users/7/actions/").status_code, 405)
        api.assert_not_called()

    @patch("admin_ui.backend.get_json", return_value={"ok": True})
    def test_delete_uses_admin_token_and_confirmation(self, api):
        self.client.cookies["go_admin_session"] = "admin"
        response = self.client.post("/admin/users/7/actions/", {"action": "delete", "confirm_id": "7"})
        self.assertRedirects(response, "/admin/users/?changed=delete", fetch_redirect_response=False)
        api.assert_called_once_with("/api/v1/admin/users/7/actions", "admin", "POST",
                                    {"action": "delete", "confirm_id": "7"})

    @patch("admin_ui.backend.get_json")
    def test_expired_admin_login_form_is_reissued_without_attempting_login(self, api):
        client = Client(enforce_csrf_checks=True)
        client.get("/admin/login/")
        response = client.post("/admin/login/", {
            "login": "admin@example.invalid", "password": "for-testing-only",
            "csrfmiddlewaretoken": "a" * 32,
        })
        self.assertContains(response, "Форма входа обновилась", status_code=403)
        self.assertNotContains(response, "for-testing-only", status_code=403)
        api.assert_not_called()

    @patch("admin_ui.backend.get_json")
    def test_ordinary_session_goes_to_separate_login(self, api):
        self.client.cookies["go_session"] = "ordinary"
        self.assertRedirects(self.client.get("/admin/users/"), "/admin/login/")
        api.assert_not_called()

    @patch("admin_ui.backend.get_json")
    def test_admin_login_sets_scoped_cookie(self, api):
        api.return_value = {"token": "admin"}
        response = self.client.post("/admin/login/", {"login": "admin@example.invalid", "password": "for-testing-only"})
        self.assertRedirects(response, "/admin/", fetch_redirect_response=False)
        api.assert_called_once_with("/api/v1/admin/login", method="POST", data={
            "login": "admin@example.invalid", "password": "for-testing-only",
        })
        self.assertEqual(response.cookies["go_admin_session"]["path"], "/admin/")
        self.assertNotIn("go_session", response.cookies)

    @patch("admin_ui.backend.get_json")
    def test_admin_page_never_presents_teaching_navigation(self, api):
        self.client.cookies["go_admin_session"] = "admin"
        api.return_value = {"users": {"student": 4}, "imports": []}
        response = self.client.get("/admin/")
        self.assertContains(response, "Пользователи")
        self.assertContains(response, "Последний импорт")
        self.assertContains(response, 'href="/admin/users/?role=student"')
        self.assertNotContains(response, "/teacher/")
        api.assert_called_once_with("/api/v1/admin/overview", "admin")

    @patch("admin_ui.backend.get_json")
    def test_import_history_displays_filtered_failures_with_local_time(self, api):
        self.client.cookies["go_admin_session"] = "admin"
        api.return_value = {"imports": [{
            "id": 21, "source": "kompege.ru", "status": "completed_with_errors",
            "started_at": "2026-12-05T13:00:00Z", "added": 10, "updated": 2, "errors": 1,
            "details": [{"ref": "123", "reason": "Ошибка чтения условия"}],
        }]}
        response = self.client.get("/admin/imports/?source=kompege.ru&errors=1")
        self.assertContains(response, "05.12.2026 · 16:00 МСК")
        self.assertContains(response, "Ошибка чтения условия")
        api.assert_called_once_with("/api/v1/admin/imports?source=kompege.ru&errors=1", "admin")

    @patch("admin_ui.backend.get_json")
    def test_invalid_admin_cookie_is_cleared(self, api):
        self.client.cookies["go_admin_session"] = "invalid"
        api.side_effect = BackendError(401, "Требуется вход")
        response = self.client.get("/admin/imports/")
        self.assertRedirects(response, "/admin/login/", fetch_redirect_response=False)
        self.assertEqual(response.cookies["go_admin_session"].value, "")
