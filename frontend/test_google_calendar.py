from io import BytesIO
from unittest.mock import patch

from django.test import SimpleTestCase, override_settings

import backend_client as backend


@override_settings(ALLOWED_HOSTS=["testserver"])
class GoogleCalendarTests(SimpleTestCase):
    api_path = "/api/v1/teacher/google-calendar"
    page = "/teacher/calendar/google/"

    def setUp(self):
        self.client.cookies["go_session"] = "fixture-session"

    @patch("backend_client.get_json")
    def test_connected_page_shows_moscow_windows_and_pending_export(self, api):
        self.client.cookies["edtech_tz"] = "Europe/Moscow"
        api.side_effect = [
            {"role": "teacher", "name": "Тест"},
            {"enabled": True, "connected": True,
             "windows": [{"start": "2030-12-04T06:00:00Z", "end": "2030-12-04T07:00:00Z"}],
             "lessons": [{"id": 5, "title": "Занятие", "start_at": "2030-12-04T10:00:00Z",
                          "end_at": "2030-12-04T11:00:00Z", "sync_status": "pending"}]},
        ]
        response = self.client.get(self.page + "?day=2030-12-04")
        self.assertContains(response, "09:00–10:00 · 60 мин")
        self.assertContains(response, "new=1&amp;slot=09%3A00&amp;minutes=60")
        self.assertContains(response, "Требуется синхронизация")
        self.assertEqual(response["Referrer-Policy"], "same-origin")
        api.assert_called_with(self.api_path + "?day=2030-12-04&timezone=Europe%2FMoscow", "fixture-session")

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

    @patch("backend_client.get_json")
    def test_denial_and_provider_failure_are_not_the_same_result(self, api):
        api.return_value = {"connected": False}
        for problem, result in [("access_denied", "cancelled"), ("server_error", "error"),
                                ("unauthorized_client", "google_setup")]:
            response = self.client.get(self.page + "callback/", {"state": "canary-state", "error": problem,
                                       "error_description": "sensitive-canary"})
            self.assertRedirects(response, self.page + "?result=" + result, fetch_redirect_response=False)
            self.assertEqual(response["Referrer-Policy"], "no-referrer")
            api.assert_called_with(self.api_path + "/callback", "fixture-session", "POST",
                                   {"code": "", "state": "canary-state"})

    @patch("backend_client.get_json")
    def test_expired_state_redirects_to_a_specific_recovery_instruction(self, api):
        api.side_effect = backend.BackendError(400, "canary-not-for-the-query")
        response = self.client.get(self.page + "callback/", {"state": "not-current", "code": "private"})
        self.assertRedirects(response, self.page + "?result=expired", fetch_redirect_response=False)

    @override_settings(BACKEND_TIMEOUT=3)
    @patch("backend_client.build_opener")
    def test_calendar_calls_have_time_for_multiple_provider_requests(self, make_opener):
        opener = make_opener.return_value
        for path, method, extended in [(self.api_path + "?day=2030-12-04", "GET", True),
                (self.api_path + "/lessons/5/sync", "POST", True),
                ("/api/v1/teacher/lessons", "POST", True), ("/api/v1/teacher/lessons/5", "PUT", True),
                ("/api/v1/teacher/lessons/5/room/start", "POST", False), ("/api/v1/me", "GET", False)]:
            with self.subTest(path=path):
                opener.open.return_value = BytesIO(b'{}')
                backend.get_json(path, "fixture", method)
                timeout = opener.open.call_args.kwargs["timeout"]
                if extended:
                    self.assertGreater(timeout, 12)
                else:
                    self.assertEqual(timeout, 3)

    @patch("backend_client.get_json")
    def test_setup_error_from_go_keeps_only_an_allowlisted_result(self, api):
        api.side_effect = backend.BackendError(503, "not-for-query", code="google_setup")
        response = self.client.get(self.page + "callback/", {"state": "canary", "code": "private"})
        self.assertRedirects(response, self.page + "?result=google_setup", fetch_redirect_response=False)

    @patch("backend_client.get_json")
    def test_selected_zone_controls_the_queried_day_and_display(self, api):
        self.client.cookies["edtech_tz"] = "America/Los_Angeles"
        api.side_effect = [
            {"role": "teacher", "name": "Fixture"},
            {"enabled": True, "connected": True,
             "windows": [{"start": "2026-03-08T16:00:00Z", "end": "2026-03-09T04:00:00Z"}], "lessons": []},
        ]
        response = self.client.get(self.page + "?day=2026-03-08")
        api.assert_called_with(self.api_path + "?day=2026-03-08&timezone=America%2FLos_Angeles", "fixture-session")
        self.assertContains(response, "09:00–21:00")
        self.assertContains(response, "America/Los_Angeles")
