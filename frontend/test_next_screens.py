import json
from unittest.mock import call, patch

from django.test import SimpleTestCase, override_settings

from backend_client import BackendError


@override_settings(ALLOWED_HOSTS=["testserver"])
class NextScreenTests(SimpleTestCase):
    @patch("backend_client.get_json")
    def test_pick_relays_json_to_go(self, api):
        api.return_value = {"groups": []}
        payload = {"subject": "math", "exam_type": "ege", "requirements": [{"task_number": 5, "count": 2}]}
        self.client.cookies["go_session"] = "session"
        response = self.client.post("/teacher/bank/pick/", json.dumps(payload), content_type="application/json")
        self.assertEqual(response.json(), {"groups": []})
        api.assert_called_once_with("/api/v1/teacher/tasks/pick", "session", "POST", payload)

    @patch("backend_client.get_json")
    def test_worksheets_uses_read_routes_and_displays_both_statuses(self, api):
        api.side_effect = [
            {"id": 5, "role": "teacher", "name": "Тест"},
            {"worksheets": [
                {"id": 11, "title": "Черновик А", "status": "draft", "subject": "math"},
                {"id": 12, "title": "Контрольная Б", "status": "published", "subject": "informatics"},
            ], "total": 2},
        ]
        response = self.client.get("/teacher/worksheets/")
        self.assertContains(response, 'href="/teacher/builder/?draft=11"')
        self.assertContains(response, 'href="/teacher/builder/?worksheet=12"')

    @patch("backend_client.get_json")
    def test_progress_uses_latest_attempt_and_saved_answers(self, api):
        api.side_effect = [
            {"id": 5, "role": "teacher"},
            [{"id": 6, "attempt_no": 1}, {"id": 9, "attempt_no": 2}],
            [{"live_state": -1}, {"live_state": None}, {"live_state": 1}],
        ]
        response = self.client.get("/teacher/assignments/123/progress/")
        self.assertEqual(response.json(), {"progress": {"total": 3, "saved": 2}})
        self.assertEqual(api.call_args.args[0], "/api/v1/attempts/9/answers")

    @patch("backend_client.get_json", return_value={"id": 8, "role": "student"})
    def test_full_student_card_rejects_student_role(self, api):
        response = self.client.get("/teacher/students/17/")
        self.assertEqual(response.status_code, 403)
        api.assert_called_once()

    @patch("backend_client.get_json", return_value={"id": 48})
    def test_worksheet_clone_uses_existing_go_action_and_opens_new_draft(self, api):
        self.client.cookies["go_session"] = "session"
        response = self.client.post("/teacher/worksheets/12/clone/", {"title": "  Копия · Контрольная Б  "})
        self.assertRedirects(response, "/teacher/builder/?draft=48", fetch_redirect_response=False)
        api.assert_called_once_with("/api/v1/teacher/worksheets/12/clone", "session", "POST",
                                    {"title": "Копия · Контрольная Б"})

    @patch("backend_client.get_json", return_value={"ok": True})
    def test_archive_keeps_the_current_worksheet_page(self, api):
        self.client.cookies["go_session"] = "session"
        response = self.client.post("/teacher/worksheets/12/archive/", {"before_id": "24"})
        self.assertRedirects(response, "/teacher/worksheets/?before_id=24", fetch_redirect_response=False)
        api.assert_called_once_with("/api/v1/teacher/worksheets/12/archive", "session", "POST", None)

    @patch("backend_client.get_json")
    def test_bulk_archive_reports_partial_failure_and_stops_before_remaining_variants(self, api):
        self.client.cookies["go_session"] = "session"
        api.side_effect = [
            {"id": 5, "role": "teacher"}, {}, BackendError(409, "Вариант недоступен"),
            {"worksheets": []},
        ]
        response = self.client.post("/teacher/worksheets/?subject=math", {"worksheet": ["12", "13", "14"]})
        self.assertContains(response, "Перенесено в архив 1 из 3 вариантов. Вариант недоступен", status_code=409)
        self.assertEqual(api.call_args_list, [
            call("/api/v1/me", "session"),
            call("/api/v1/teacher/worksheets/12/archive", "session", "POST", None),
            call("/api/v1/teacher/worksheets/13/archive", "session", "POST", None),
            call("/api/v1/teacher/worksheets?limit=21&before_id=0&subject=math", "session"),
        ])

    @patch("backend_client.get_json")
    def test_worksheet_actions_require_post_and_allow_only_clone_and_archive(self, api):
        self.assertEqual(self.client.get("/teacher/worksheets/12/clone/").status_code, 405)
        self.assertEqual(self.client.post("/teacher/worksheets/12/publish/").status_code, 404)
        self.assertEqual(self.client.post("/teacher/worksheets/12/clone/", {"title": " "}).status_code, 400)
        api.assert_not_called()
