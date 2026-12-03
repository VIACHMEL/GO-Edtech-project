from unittest.mock import patch

from django.test import SimpleTestCase, override_settings


@override_settings(ALLOWED_HOSTS=["testserver"])
class GoogleCalendarTests(SimpleTestCase):
    api_path = "/api/v1/teacher/google-calendar"
    page = "/teacher/calendar/google/"

    def setUp(self):
        self.client.cookies["go_session"] = "fixture-session"

    @patch("backend_client.get_json")
    def test_connected_page_shows_moscow_windows_and_pending_export(self, api):
        api.side_effect = [
            {"role": "teacher", "name": "Тест"},
            {"enabled": True, "connected": True,
             "windows": [{"start": "2030-12-04T06:00:00Z", "end": "2030-12-04T07:00:00Z"}],
             "lessons": [{"id": 5, "title": "Занятие", "start_at": "2030-12-04T10:00:00Z",
                          "end_at": "2030-12-04T11:00:00Z", "sync_status": "pending"}]},
        ]
        response = self.client.get(self.page + "?day=2030-12-04")
        self.assertContains(response, "09:00–10:00")
        self.assertContains(response, "Требуется синхронизация")
        self.assertEqual(response["Referrer-Policy"], "same-origin")
        api.assert_called_with(self.api_path + "?day=2030-12-04", "fixture-session")

    @patch("backend_client.get_json")
    def test_sync_posts_lesson_id_and_retains_date(self, api):
        api.side_effect = [{"role": "teacher"}, {"ok": True}]
        response = self.client.post(self.page, {"action": "sync", "day": "2030-12-04", "lesson_id": "5"})
        self.assertRedirects(response, self.page + "?day=2030-12-04&result=synced", fetch_redirect_response=False)
        api.assert_called_with(self.api_path + "/lessons/5/sync", "fixture-session", "POST", {})

    @patch("backend_client.get_json")
    def test_callback_forwards_proof_with_session_but_drops_it_from_redirect(self, api):
        api.return_value = {"connected": True}
        response = self.client.get(self.page + "callback/?code=fixture-code&state=fixture-state")
        self.assertRedirects(response, self.page + "?result=connected", fetch_redirect_response=False)
        self.assertEqual(response["Referrer-Policy"], "no-referrer")
        api.assert_called_once_with(self.api_path + "/callback", "fixture-session", "POST",
                                    {"code": "fixture-code", "state": "fixture-state"})

    @patch("backend_client.get_json", return_value={"role": "student"})
    def test_student_cannot_open_integration(self, api):
        self.assertEqual(self.client.get(self.page).status_code, 403)
        api.assert_called_once_with("/api/v1/me", "fixture-session")
