from unittest.mock import patch

from django.test import SimpleTestCase, override_settings

from backend_client import BackendError


@override_settings(ALLOWED_HOSTS=["testserver"])
class HistoryTests(SimpleTestCase):
    def setUp(self):
        self.client.cookies["go_session"] = "session"

    @patch("backend_client.get_json")
    def test_student_history_uses_only_their_published_attempts_in_period(self, api):
        data = {
            "/api/v1/me": {"id": 5, "role": "student"},
            "/api/v1/student/assignments?limit=11": [
                {"id": 8, "worksheet_id": 3, "student_id": 5, "worksheet_title": "Уравнения"},
            ],
            "/api/v1/assignments/8/attempts": [
                {"id": 11, "status": "reviewed", "attempt_no": 1, "submitted_at": "2026-11-28T22:00:00Z",
                 "result_published_at": "2026-11-29T09:00:00Z"},
                {"id": 12, "status": "reviewed", "attempt_no": 2, "submitted_at": "2026-11-29T10:00:00Z",
                 "result_published_at": "2026-11-29T11:00:00Z"},
                {"id": 13, "status": "submitted", "attempt_no": 3, "submitted_at": "2026-11-29T12:00:00Z"},
                {"id": 10, "status": "reviewed", "attempt_no": 4, "submitted_at": "2026-11-28T10:00:00Z",
                 "result_published_at": "2026-11-29T13:00:00Z"},
            ],
            "/api/v1/attempts/11/answers": [{"max_score": "1.00", "result": {"score": "0.50", "comment": ""}}],
            "/api/v1/attempts/12/answers": [{"max_score": "2.00", "result": {"score": "1.00", "comment": "Проверь знак"}}],
        }
        api.side_effect = lambda path, token: data[path]
        response = self.client.get("/student/statistics/?from=2026-11-29&to=2026-11-29")
        self.assertEqual(response.context["summary"]["count"], 2)
        self.assertEqual(response.context["summary"]["percent"], 50)
        self.assertContains(response, "/student/attempts/12/result/")
        self.assertContains(response, "/student/attempts/11/result/")
        self.assertContains(response, "29.11.2026, 01:00")
        self.assertContains(response, 'href="/student/" aria-label="GO — главная кабинета"')
        self.assertContains(response, 'href="/student/statistics/">Сбросить</a>')
        self.assertNotContains(response, "/student/attempts/13/result/")
        self.assertNotContains(response, "/student/attempts/10/result/")

    @patch("backend_client.get_json")
    def test_correction_copies_only_selected_errors_from_pinned_items_in_source_order(self, api):
        api.side_effect = [
            {"id": 2, "role": "teacher"},
            {"id": 9, "worksheet_id": 3, "assignment_id": 4, "status": "reviewed",
             "result_published_at": "2026-11-29T12:00:00Z"},
            {"id": 4, "student_id": 5},
            [{"worksheet_item_id": 50, "is_correct": False}, {"worksheet_item_id": 51, "is_correct": True},
             {"worksheet_item_id": 52, "is_correct": False}],
            {"subject": "math", "title": "Дроби", "items": [
                {"id": 50, "position": 1, "task_version_id": 150, "max_score": "1.00", "settings": {}},
                {"id": 51, "position": 2, "task_version_id": 151, "max_score": "2.00", "settings": {}},
                {"id": 52, "position": 3, "task_version_id": 152, "max_score": "3.00", "settings": {"hint": True}},
            ]},
            {"id": 18},
        ]
        response = self.client.post("/teacher/reviews/9/correction/", {"item": ["52", "50"]})
        self.assertRedirects(response, "/teacher/builder/?draft=18", fetch_redirect_response=False)
        api.assert_called_with("/api/v1/teacher/worksheets/draft", "session", "POST", {
            "subject": "math", "title": "Работа над ошибками · Дроби", "max_attempts": 1, "expected_revision": 0,
            "items": [
                {"task_version_id": 150, "max_score": "1.00", "settings": {}},
                {"task_version_id": 152, "max_score": "3.00", "settings": {"hint": True}},
            ],
        })

    @patch("backend_client.get_json")
    def test_correction_rejects_foreign_attempt_before_writing(self, api):
        api.side_effect = [{"id": 2, "role": "teacher"}, BackendError(404, "Попытка не найдена")]
        response = self.client.post("/teacher/reviews/9/correction/", {"item": ["50"]})
        self.assertEqual(response.status_code, 404)
        self.assertEqual(api.call_count, 2)

    @patch("backend_client.get_json")
    def test_student_comments_link_only_published_feedback_to_the_original_position(self, api):
        data = {
            "/api/v1/me": {"id": 5, "role": "student"},
            "/api/v1/student/assignments?limit=11&before_id=50": [
                {"id": 8, "worksheet_id": 3, "student_id": 5, "worksheet_title": "Уравнения"},
            ],
            "/api/v1/assignments/8/attempts": [
                {"id": 11, "status": "reviewed", "attempt_no": 1, "submitted_at": "2026-11-29T09:00:00Z",
                 "result_published_at": "2026-11-29T11:00:00Z"},
                {"id": 12, "status": "submitted", "attempt_no": 2, "submitted_at": "2026-11-29T12:00:00Z"},
            ],
            "/api/v1/attempts/11/answers": [
                {"worksheet_item_id": 41, "position": 1, "result": {"comment": "Проверь знак < 0"}},
                {"worksheet_item_id": 42, "position": 2, "result": {"comment": ""}},
            ],
        }
        api.side_effect = lambda path, token: data[path]
        response = self.client.get("/student/comments/?from=2026-11-29&before_id=50")
        self.assertContains(response, "Проверь знак &lt; 0")
        self.assertContains(response, "/student/attempts/11/result/#answer-41")
        self.assertContains(response, '/student/comments/?from=2026-11-29')
        self.assertNotContains(response, "#answer-42")
        self.assertNotContains(response, "/student/attempts/12/result/")
        self.assertEqual(response["Cache-Control"], "no-store")
        api.assert_any_call("/api/v1/student/assignments?limit=11&before_id=50", "session")

    @patch("backend_client.get_json")
    def test_student_comments_reject_teacher_session(self, api):
        api.return_value = {"id": 2, "role": "teacher"}
        response = self.client.get("/student/comments/")
        self.assertEqual(response.status_code, 403)
        api.assert_called_once_with("/api/v1/me", "session")
