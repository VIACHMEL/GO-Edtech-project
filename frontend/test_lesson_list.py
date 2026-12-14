from datetime import datetime, timezone
from unittest.mock import patch

from django.test import SimpleTestCase


class LessonListTests(SimpleTestCase):
    def setUp(self):
        self.client.cookies["edtech_tz"]="Europe/Moscow"

    @patch("lesson_ui.datetime")
    @patch("lesson_ui.backend.get_json")
    def test_lesson_list_opens_individual_and_group_rooms(self, api, clock):
        clock.now.return_value = datetime(2026, 12, 4, tzinfo=timezone.utc)
        lesson = {"title": "Демо", "start_at": "2026-12-05T13:00:00Z", "end_at": "2026-12-05T14:00:00Z"}
        api.side_effect = [
            {"role": "teacher", "name": "Учитель"},
            [{"id": 2, "individual": True, "title": "Прошлый урок",
              "start_at": "2026-12-03T13:00:00Z", "end_at": "2026-12-03T14:00:00Z"},
             {**lesson, "id": 3, "individual": True}, {**lesson, "id": 4, "individual": False}],
        ]
        response = self.client.get("/teacher/lessons/?month=2026-12")
        self.assertContains(response, 'href="/teacher/lessons/3/"')
        self.assertContains(response, 'href="/teacher/lessons/4/"')
        self.assertContains(response, "Групповой урок")
        self.assertContains(response, "Ближайший урок")
        self.assertEqual(response.content.decode().count('href="/teacher/lessons/3/"'),1)
        self.assertContains(response, "Не были начаты")
        self.assertContains(response, "Декабрь 2026")
        self.assertContains(response, "16:00")
        self.assertContains(response, "?view=month&amp;day=2026-12-05&amp;edit=3#lesson-form")
        html = response.content.decode()
        self.assertLess(html.index("Прошедшие по расписанию"), html.index("Прошлый урок"))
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

    @patch("lesson_ui.backend.get_json")
    def test_waiting_room_private_plan_is_teacher_only(self, api):
        room = {"title":"План", "start_at":"2030-12-01T10:00:00Z", "end_at":"2030-12-01T11:00:00Z",
                "started_at":None, "activities":[], "individual":True, "prepared":[{"id":7,"title":"Закрытая подготовка"}]}
        api.side_effect = [{"role":"teacher"},room,{"worksheets":[]}]
        r=self.client.get("/teacher/lessons/4/")
        self.assertContains(r,"Закрытая подготовка")
        self.assertContains(r,"Убрать из урока")
        api.side_effect=[{"role":"student"},room]
        r=self.client.get("/student/lessons/4/")
        self.assertNotContains(r,"Закрытая подготовка")
        self.assertNotContains(r,"Подготовить материалы")
