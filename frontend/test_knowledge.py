from unittest.mock import patch

from django.test import SimpleTestCase

from knowledge_ui import youtube_cover


class KnowledgePageTests(SimpleTestCase):
    def setUp(self):
        self.client.cookies["go_session"] = "mock-session"

    def test_video_cover_uses_youtube_video_id(self):
        cover = "https://i.ytimg.com/vi/M7lc1UVf-VE/mqdefault.jpg"
        self.assertEqual(youtube_cover("https://youtu.be/M7lc1UVf-VE?t=20"), ("youtu.be", cover))
        self.assertEqual(youtube_cover("https://www.youtube.com/shorts/M7lc1UVf-VE"), ("www.youtube.com", cover))
        self.assertEqual(youtube_cover("https://youtu.be.example.invalid/M7lc1UVf-VE")[1], "")

    @patch("backend_client.get_json")
    def test_student_renders_video_and_document_with_same_card_component(self, api):
        api.side_effect = [
            {"id": 5, "role": "student", "name": "Ученик"},
            [
                {"id": 12, "title": "План решения", "url": "", "file_name": "План.docx",
                 "teacher_name": "Анна", "exam_type": "oge", "subject": "math", "task_number": 5},
                {"id": 10, "title": "Разбор", "url": "https://youtu.be/M7lc1UVf-VE", "teacher_name": "Анна"},
            ],
        ]
        page = self.client.get("/student/knowledge/")
        self.assertContains(page, 'class="bank-card knowledge-card"', count=2)
        self.assertContains(page, "ОГЭ · Математика · № 5")
        self.assertContains(page, '/api/v1/student/knowledge/materials/12/preview')
        self.assertContains(page, '/api/v1/student/knowledge/materials/12/download')
        self.assertContains(page, "https://i.ytimg.com/vi/M7lc1UVf-VE/mqdefault.jpg")

    @patch("backend_client.get_teacher_students", return_value={"students": []})
    @patch("backend_client.get_json", return_value={"id": 6, "role": "teacher", "name": "Анна"})
    def test_exam_and_number_must_match(self, api, students):
        page = self.client.post("/teacher/knowledge/new/", {
            "title": "Разбор", "url": "https://youtu.be/M7lc1UVf-VE", "exam": "oge:math", "task_number": "26",
        })
        self.assertContains(page, "Выберите экзамен и номер задания из списка.", status_code=400)
        api.assert_called_once_with("/api/v1/me", "mock-session")
