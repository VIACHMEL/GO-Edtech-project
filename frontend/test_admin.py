from unittest.mock import patch

from django.test import Client, SimpleTestCase

from backend_client import BackendError


class AdminCabinetTests(SimpleTestCase):
    def setUp(self):
        self.client.cookies["edtech_tz"]="Europe/Moscow"

    @patch("admin_ui.backend.get_json")
    def test_password_change_requires_admin_cookie_and_csrf(self, api):
        fields = {"password": "new-demo-password", "confirm": "new-demo-password"}
        self.client.cookies["go_session"] = "ordinary"
        self.assertRedirects(self.client.post("/admin/users/7/password/", fields), "/admin/login/",
                             fetch_redirect_response=False)
        client = Client(enforce_csrf_checks=True)
        client.cookies["go_admin_session"] = "admin"
        self.assertEqual(client.post("/admin/users/7/password/", fields).status_code, 403)
        self.assertEqual(client.get("/admin/users/7/password/").status_code, 405)
        api.assert_not_called()

    @patch("admin_ui.backend.get_json", return_value={"ok": True, "session_revoked": True})
    def test_password_change_uses_admin_token_and_clears_revoked_self_session(self, api):
        self.client.cookies["go_admin_session"] = "admin"
        password = "new-demo-password"
        response = self.client.post("/admin/users/7/password/", {"password": password, "confirm": password})
        self.assertRedirects(response, "/admin/login/", fetch_redirect_response=False)
        self.assertNotContains(response, password, status_code=302)
        self.assertEqual(response.cookies["go_admin_session"].value, "")
        api.assert_called_once_with("/api/v1/admin/users/7/password", "admin", "POST", {"password": password})

    @patch("admin_ui.backend.get_json")
    def test_password_confirmation_failure_does_not_forward_or_echo_secrets(self, api):
        self.client.cookies["go_admin_session"] = "admin"
        api.return_value = {"id": 7, "name": "Администратор", "role": "admin", "status": "active", "self": True}
        response = self.client.post("/admin/users/7/password/", {
            "password": "new-demo-password", "confirm": "different-demo-password",
        })
        self.assertContains(response, "Пароли не совпадают", status_code=400)
        self.assertNotContains(response, "new-demo-password", status_code=400)
        self.assertNotContains(response, "different-demo-password", status_code=400)
        self.assertContains(response, "Заменить пароль", status_code=400)
        api.assert_called_once_with("/api/v1/admin/users/7", "admin")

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
        api.return_value = {"bank": {"total": 371, "by_source": {"kompege.ru": 271, "giagid.ru": 100}}, "imports": [{
            "id": 21, "source": "kompege.ru", "status": "completed_with_errors",
            "started_at": "2026-12-05T13:00:00Z", "added": 10, "updated": 2, "errors": 1,
            "details": [{"ref": "123", "reason": "Ошибка чтения условия"}],
        }]}
        response = self.client.get("/admin/imports/?source=kompege.ru&errors=1")
        self.assertContains(response, "05.12.2026 · 16:00")
        self.assertContains(response, "Ошибка чтения условия")
        self.assertContains(response, "Заданий в банке")
        self.assertContains(response, "371")
        self.assertContains(response, "ГИАгид")
        api.assert_called_once_with("/api/v1/admin/imports?source=kompege.ru&errors=1", "admin")

    @patch("admin_ui.backend.get_json")
    def test_overview_separates_current_bank_from_zero_added_last_run(self, api):
        self.client.cookies["go_admin_session"] = "admin"
        run = {"id": 8, "source": "kompege.ru", "status": "completed_with_errors", "added": 0, "updated": 0, "errors": 1}
        api.return_value = {"users": {}, "imports": [run], "sources": {"kompege.ru": run},
                            "bank": {"total": 271, "by_source": {"kompege.ru": 271}}}
        response = self.client.get("/admin/")
        self.assertContains(response, "Заданий в банке")
        self.assertContains(response, "271")
        self.assertContains(response, "За последний запуск: добавлено 0")

    @patch("admin_ui.backend.get_json")
    def test_invalid_admin_cookie_is_cleared(self, api):
        self.client.cookies["go_admin_session"] = "invalid"
        api.side_effect = BackendError(401, "Требуется вход")
        response = self.client.get("/admin/imports/")
        self.assertRedirects(response, "/admin/login/", fetch_redirect_response=False)
        self.assertEqual(response.cookies["go_admin_session"].value, "")
