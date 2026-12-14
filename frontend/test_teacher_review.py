from unittest.mock import call, patch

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
    def test_selected_autograding_respects_revisions_and_keeps_manual_grades(self, api):
        self.first["can_auto_grade"] = self.second["can_auto_grade"] = True
        self.second["score"] = "0.5"
        self.second["grade_status"] = "manual"
        api.side_effect = self.view_context()
        response = self.client.post("/teacher/reviews/13/selection/", {"item": ["7:2", "8:3"]})
        self.assertEqual(response.status_code, 409)
        self.assertEqual(api.call_count, 4)

        api.reset_mock()
        api.side_effect = [*self.view_context(), {}]
        response = self.client.post("/teacher/reviews/13/selection/?tab=review&student=5", {"item": ["7:2"]})
        self.assertRedirects(response, "/teacher/reviews/13/?tab=review&student=5", fetch_redirect_response=False)
        self.assertEqual(api.call_args, call("/api/v1/attempts/13/answers/7/auto-grade", "test-token", "POST", {"revision": 2}))

    @patch("backend_client.get_json")
    def test_selected_answer_uses_full_condition_and_private_materials(self, api):
        api.side_effect = self.view_context()
        response = self.client.get("/teacher/reviews/13/?item=8")
        self.assertContains(response, "<strong>структурой</strong>", html=True)
        self.assertNotContains(response, "Запасной текст")
        self.assertContains(response, "/api/v1/attempts/13/items/8/materials/9")
        self.assertContains(response, "Решение второго задания", count=2)  # сводная таблица и открытое задание
        api.assert_called_with("/api/v1/attempts/13/answers?view=review", "test-token")

    @patch("backend_client.get_json")
    def test_submitted_review_opens_an_editable_task_alongside_the_assignment_list(self, api):
        api.side_effect = self.view_context()
        response = self.client.get("/teacher/reviews/13/")
        self.assertContains(response, "Задания варианта")
        self.assertContains(response, '?item=8&amp;tab=review')
        self.assertContains(response, "Сохранить оценку и комментарий")

    @patch("backend_client.get_json")
    def test_grade_error_preserves_selected_task_and_unsaved_form(self, api):
        api.side_effect = [BackendError(400, "Балл выходит за диапазон"), *self.view_context()]
        response = self.client.post("/teacher/reviews/13/answers/8/", {
            "action": "review", "revision": "3", "score": "2,5", "comment": "Объясни второй шаг",
        })
        self.assertEqual(response.status_code, 400)
        self.assertContains(response, "Балл выходит за диапазон", status_code=400)
        self.assertContains(response, 'id="answer-8"', status_code=400)
        self.assertContains(response, "Последний выбор: 2,5", status_code=400)
        self.assertNotContains(response, 'type="radio" name="score" value="2,5"', status_code=400)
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

    @patch("backend_client.get_json")
    def test_workspace_prioritizes_ungraded_answer_and_allows_explicit_selection(self, api):
        self.first.update(score="0", is_correct=False)
        api.side_effect = self.view_context()
        response = self.client.get("/teacher/reviews/13/")
        self.assertEqual(response.context["active_answer"]["worksheet_item_id"], 8)
        self.assertNotContains(response, 'id="publish-result"')
        api.side_effect = self.view_context()
        response = self.client.get("/teacher/reviews/13/?item=7")
        self.assertEqual(response.context["active_answer"]["worksheet_item_id"], 7)

    @patch("backend_client.get_json")
    def test_student_explicit_item_is_readable_only_after_publication(self, api):
        answer = {"worksheet_item_id": 7, "position": 1, "content": "Условие",
                  "answer_text": "12", "max_score": "2",
                  "result": {"is_correct": False, "score": "1", "comment": "Обратная связь"}}
        for published in (False, True):
            with self.subTest(published=published):
                attempt = dict(self.attempt, status="reviewed" if published else "submitted",
                               result_published_at="2026-12-01T10:00:00Z" if published else None)
                api.side_effect = [{"role": "student"}, attempt, {"feedback_mode": "after_review"}, [answer.copy()]]
                response = self.client.get("/student/attempts/13/result/?view=result&item=7")
                self.assertEqual(response.status_code, 200)
                if published:
                    self.assertContains(response, "Обратная связь")
                    self.assertEqual(response.context["selected_answer"]["worksheet_item_id"], 7)
                else:
                    self.assertIsNone(response.context["selected_answer"])
                    self.assertNotContains(response, "Обратная связь")
                    self.assertNotContains(response, 'data-mark="partial"')

    @patch("backend_client.get_json")
    def test_publish_preview_names_actual_student_and_comments(self, api):
        self.first.update(score="1", comment="Отлично", is_correct=True)
        self.second.update(score="0", comment="", is_correct=False, exam_type="oge", exam_number=21)
        api.side_effect = self.view_context()
        response = self.client.get("/teacher/reviews/13/?tab=review&item=7")
        self.assertEqual(response.context["comment_count"],1)
        self.assertEqual(response.context["next_error"]["worksheet_item_id"],8)
        self.assertContains(response, "<strong>Анна</strong>", html=True)
        self.assertContains(response, "Комментариев к заданиям")
        self.assertContains(response, "Задание 2 →")
        self.assertNotContains(response, "Следующая ошибка")
        self.assertContains(response, "ОГЭ № 21")
        self.assertNotContains(response, "condition-preview.js")

    @patch("backend_client.get_json")
    def test_auto_checked_work_has_no_repeat_grading_controls(self, api):
        for a in (self.first, self.second):
            a.update(score="0", grade_status="auto", is_correct=False, can_auto_grade=True)
        api.side_effect = self.view_context()
        result = self.client.get("/teacher/reviews/13/")
        self.assertNotContains(result, "data-review-mode")
        self.assertNotContains(result, "Проверить автоматически")
        self.assertContains(result, "Опубликовать результат")
        self.assertContains(result, "Автопроверка")
