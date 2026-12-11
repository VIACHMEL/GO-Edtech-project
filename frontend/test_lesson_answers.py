from unittest.mock import patch

from django.test import SimpleTestCase

from backend_client import BackendError


class LessonAnswerTests(SimpleTestCase):
    url = "/teacher/lessons/29/attempts/13/answers/"

    @patch("lesson_ui.backend.get_json")
    def test_reads_only_saved_answer_fields_for_lesson_attempt(self, api):
        name = "a" * 64 + ".png"
        api.side_effect = [
            {"started_at": "2026-12-03T10:00:00Z", "activities": [{"attempt_id": 13}]},
            [{"worksheet_item_id": 7, "text": "42", "data": {"photos": [name]},
              "answer_revision": 2, "expected_answer": "secret", "live_state": 1},
             {"worksheet_item_id": 8, "text": "no", "live_state": 0},
             {"worksheet_item_id": 9, "text": "   ", "data": {"photos": [name]}, "live_state": 0},
             {"worksheet_item_id": 10, "text": "long answer", "live_state": None},
             {"worksheet_item_id": 11, "text": "", "live_state": -1}],
        ]
        self.client.cookies["go_session"] = "teacher-session"
        response = self.client.get(self.url)
        self.assertEqual(response.status_code, 200)
        self.assertEqual(response["Cache-Control"], "no-store")
        self.assertEqual(response.json(), {"answers": [
            {"id": 7, "text": "42", "photo_urls": [f"/attempts/13/answers/7/photos/{name}/"], "verdict": "correct"},
            {"id": 8, "text": "no", "photo_urls": [], "verdict": "incorrect"},
            {"id": 9, "text": "   ", "photo_urls": [f"/attempts/13/answers/9/photos/{name}/"], "verdict": None},
            {"id": 10, "text": "long answer", "photo_urls": [], "verdict": None},
            {"id": 11, "text": "", "photo_urls": [], "verdict": None},
        ]})
        self.assertEqual([call.args for call in api.call_args_list], [
            ("/api/v1/teacher/lessons/29/room", "teacher-session"),
            ("/api/v1/attempts/13/answers", "teacher-session"),
        ])

    @patch("lesson_ui.backend.get_json", side_effect=BackendError(403, "Недоступно"))
    def test_rejects_student_before_reading_attempt(self, api):
        response = self.client.get(self.url)
        self.assertEqual(response.status_code, 403)
        api.assert_called_once_with("/api/v1/teacher/lessons/29/room", "")

    @patch("lesson_ui.backend.get_json", return_value={
        "started_at": "2026-12-03T10:00:00Z", "activities": [{"attempt_id": 14}],
    })
    def test_does_not_read_an_attempt_from_another_lesson(self, api):
        self.assertEqual(self.client.get(self.url).status_code, 404)
        api.assert_called_once()

    @patch("lesson_ui.backend.get_json", side_effect=BackendError(404, "Недоступно"))
    def test_rejects_a_teacher_outside_the_lesson(self, api):
        self.assertEqual(self.client.get(self.url).status_code, 404)
        api.assert_called_once()

    def test_only_live_lesson_removes_manual_save_and_only_teacher_receives_poll_url(self):
        for lesson, teacher in [(29, True), (29, False), (None, False)]:
            with self.subTest(lesson=lesson, teacher=teacher):
                variant = {"id": 13, "title": "Вариант", "lesson_id": lesson, "is_teacher": teacher,
                           "can_answer": not teacher, "tasks": [{"id": 7, "title": "Задание"}]}
                with patch("backend_client.get_json", side_effect=[variant, []]):
                    page = self.client.get("/solve/?attempt=13")
                self.assertEqual(page.status_code, 200)
                self.assertEqual('id="solve-save"' in page.content.decode(), not lesson)
                self.assertEqual('data-live-url=' in page.content.decode(), bool(teacher and lesson))
