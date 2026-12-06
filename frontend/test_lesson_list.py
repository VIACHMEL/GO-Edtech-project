from unittest.mock import patch

from django.test import SimpleTestCase


class LessonListTests(SimpleTestCase):
    @patch("lesson_ui.backend.get_json")
    def test_lesson_list_opens_individual_and_group_rooms(self, api):
        lesson = {"title": "Демо", "start_at": "2026-12-05T13:00:00Z", "end_at": "2026-12-05T14:00:00Z"}
        api.side_effect = [
            {"role": "teacher", "name": "Учитель"},
            [{**lesson, "id": 3, "individual": True}, {**lesson, "id": 4, "individual": False}],
        ]
        response = self.client.get("/teacher/lessons/?month=2026-12")
        self.assertContains(response, 'href="/teacher/lessons/3/"')
        self.assertContains(response, 'href="/teacher/lessons/4/"')
        self.assertContains(response, "Групповое занятие")
        api.assert_called_with("/api/v1/teacher/lessons?from=2026-12-01&to=2027-01-01", "")

    @patch("lesson_ui.backend.get_json")
    def test_group_teacher_room_groups_one_material_with_two_personal_attempts(self, api):
        lesson = {"title": "Демо", "participant": "Группа", "start_at": "2026-12-05T13:00:00Z",
                  "end_at": "2026-12-05T14:00:00Z", "started_at": "2026-12-05T13:00:00Z",
                  "individual": False, "activities": [
                      {"worksheet_id": 8, "attempt_id": 13, "title": "Общий вариант", "student_name": "Аня"},
                      {"worksheet_id": 8, "attempt_id": 14, "title": "Общий вариант", "student_name": "Борис"},
                  ]}
        api.side_effect = [{"role": "teacher", "name": "Учитель"}, lesson, {"worksheets": []}]
        response = self.client.get("/teacher/lessons/4/")
        self.assertContains(response, "Общий вариант", count=1)
        self.assertContains(response, "Аня")
        self.assertContains(response, "Борис")
        self.assertContains(response, 'href="/solve/?attempt=13"')
        self.assertContains(response, 'href="/solve/?attempt=14"')

    @patch("lesson_ui.backend.get_json", return_value={"role": "student"})
    def test_student_cannot_load_the_teacher_lesson_list(self, api):
        self.assertEqual(self.client.get("/teacher/lessons/").status_code, 403)
        api.assert_called_once_with("/api/v1/me", "")
