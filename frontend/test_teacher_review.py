from unittest.mock import patch

from django.test import SimpleTestCase

from backend_client import BackendError


class TeacherReviewTests(SimpleTestCase):
    def setUp(self):
        self.client.cookies["go_session"] = "test-token"
        self.attempt = {"id": 13, "assignment_id": 8, "attempt_no": 2, "status": "submitted"}
        self.first = {"worksheet_item_id": 7, "position": 1, "answer_revision": 2, "max_score": "1.00"}
        self.second = {
            "worksheet_item_id": 8, "position": 2, "answer_revision": 3, "max_score": "1.00",
            "content": "Запасной текст", "condition_html": "<p>Условие со <strong>структурой</strong></p>",
            "materials": [{"name": "Приложение", "url": "/api/v1/attempts/13/items/8/materials/9"}],
            "text": "Решение второго задания", "expected_answer": "Эталон",
        }

    def view_context(self):
        return [
            {"id": 5, "role": "teacher"}, self.attempt,
            {"worksheet_title": "Дроби", "student_name": "Анна"}, [self.first, self.second],
        ]

    @patch("backend_client.get_json")
    def test_selected_answer_uses_full_condition_and_private_materials(self, api):
        api.side_effect = self.view_context()
        response = self.client.get("/teacher/reviews/13/?item=8")
        self.assertContains(response, "<strong>структурой</strong>", html=True)
        self.assertNotContains(response, "Запасной текст")
        self.assertContains(response, "/api/v1/attempts/13/items/8/materials/9")
        self.assertContains(response, "Решение второго задания", count=1)
        api.assert_called_with("/api/v1/attempts/13/answers?view=review", "test-token")

    @patch("backend_client.get_json")
    def test_grade_error_preserves_selected_task_and_unsaved_form(self, api):
        api.side_effect = [BackendError(400, "Балл выходит за диапазон"), *self.view_context()]
        response = self.client.post("/teacher/reviews/13/answers/8/", {
            "action": "review", "revision": "3", "score": "2,5", "comment": "Объясни второй шаг",
        })
        self.assertEqual(response.status_code, 400)
        self.assertContains(response, "Балл выходит за диапазон", status_code=400)
        self.assertContains(response, 'id="answer-8"', status_code=400)
        self.assertContains(response, 'value="2,5"', status_code=400)
        self.assertContains(response, "Объясни второй шаг", status_code=400)

    @patch("backend_client.get_json")
    def test_publish_form_preserves_review_queue_query(self, api):
        self.first["score"] = self.second["score"] = "1.00"
        api.side_effect = self.view_context()
        response = self.client.get("/teacher/reviews/13/?tab=review&student=8")
        self.assertContains(response, 'action="/teacher/reviews/13/publish/?tab=review&amp;student=8"')

    @patch("backend_client.get_json")
    def test_published_results_use_clean_scores_and_mark_late_work(self, api):
        self.attempt.update(status="reviewed", result_published_at="2026-12-05T07:00:00Z", is_late=True)
        self.first.update(score="1.00", is_correct=True)
        self.second.update(score="0.50", is_correct=False)
        api.side_effect = self.view_context()
        response = self.client.get("/teacher/reviews/13/?item=8")
        self.assertContains(response, "Сдана с опозданием")
        self.assertContains(response, "1,5 из 2")
        self.assertContains(response, "0,5 из 1")
        self.assertNotContains(response, "1.00")
