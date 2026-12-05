from unittest.mock import patch

from django.test import SimpleTestCase


class LessonListTests(SimpleTestCase):
    @patch("lesson_ui.backend.get_json")
    def test_calendar_lessons_list_opens_an_individual_room_only(self, api):
        lesson = {"title": "Демо", "start_at": "2026-12-05T13:00:00Z", "end_at": "2026-12-05T14:00:00Z"}
        api.side_effect = [
            {"role": "teacher", "name": "Учитель"},
            [{**lesson, "id": 3, "individual": True}, {**lesson, "id": 4, "individual": False}],
        ]
        response = self.client.get("/teacher/lessons/?month=2026-12")
        self.assertContains(response, 'href="/teacher/lessons/3/"')
        self.assertNotContains(response, 'href="/teacher/lessons/4/"')
        self.assertContains(response, "Групповое занятие")
        api.assert_called_with("/api/v1/teacher/lessons?from=2026-12-01&to=2027-01-01", "")

    @patch("lesson_ui.backend.get_json", return_value={"role": "student"})
    def test_student_cannot_load_the_teacher_lesson_list(self, api):
        self.assertEqual(self.client.get("/teacher/lessons/").status_code, 403)
        api.assert_called_once_with("/api/v1/me", "")
