from unittest.mock import patch

from django.test import SimpleTestCase


class BankEntryTests(SimpleTestCase):
    teacher = {"id": 5, "role": "teacher", "name": "Преподаватель"}
    task = {
        "id": 42, "current_version_id": 51, "subject": "math", "exam_type": "oge",
        "task_number": 12, "task_type": "short_answer", "content_text": "Условие задания",
    }

    def setUp(self):
        self.client.cookies["go_session"] = "test-token"

    @patch("backend_client.get_json", return_value=teacher)
    def test_initial_bank_waits_for_filters_without_fetching_go_catalog(self, api):
        response = self.client.get("/teacher/bank/")
        self.assertContains(response, "Выберите экзамен и предмет")
        self.assertNotContains(response, "data-bank-task")
        api.assert_called_once_with("/api/v1/me", "test-token")

    @patch("backend_client.get_json", return_value=teacher)
    def test_sort_or_pagination_alone_cannot_open_an_unfiltered_catalog(self, api):
        response = self.client.get("/teacher/bank/?sort=id&before_id=42&limit=1",
                                   headers={"Accept": "application/json"})
        self.assertEqual(response.json(), {"tasks": [], "next_before_id": None})
        api.assert_called_once_with("/api/v1/me", "test-token")

    @patch("backend_client.get_json")
    def test_oge_math_clears_difficulty_filter_sort_and_result_badges(self, api):
        api.side_effect = [self.teacher, {"tasks": [self.task], "next_before_id": 42}]
        response = self.client.get(
            "/teacher/bank/?subject=math&exam_type=oge&difficulty=high&sort=difficulty_desc"
        )
        self.assertContains(response, "ID 42")
        self.assertNotContains(response, 'class="task-difficulty')
        self.assertContains(response, 'name="difficulty" disabled')
        self.assertNotContains(response, 'difficulty=high')
        self.assertNotContains(response, 'sort=difficulty_desc')
        api.assert_called_with(
            "/api/v1/teacher/tasks?view=catalog&subject=math&limit=20&exam_type=oge&sort=number",
            "test-token",
        )

    @patch("backend_client.get_json")
    def test_ege_informatics_keeps_difficulty_filter_and_sort(self, api):
        api.side_effect = [self.teacher, {"tasks": [], "next_before_id": None}]
        response = self.client.get(
            "/teacher/bank/?subject=informatics&exam_type=ege&difficulty=high&sort=difficulty_desc"
        )
        self.assertContains(response, 'name="difficulty"')
        self.assertNotContains(response, 'name="difficulty" disabled')
        api.assert_called_with(
            "/api/v1/teacher/tasks?view=catalog&subject=informatics&limit=20&exam_type=ege&difficulty=high&sort=difficulty_desc",
            "test-token",
        )
