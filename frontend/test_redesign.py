from unittest.mock import call, patch

from django.test import SimpleTestCase, override_settings
from backend_client import BackendError


TEACHER = {"id": 5, "role": "teacher", "name": "Лев"}
STUDENT = {"id": 6, "role": "student", "name": "Анна"}
BANK_TASK = {
    "id": 42, "current_version_id": 51, "subject": "math", "task_number": 12, "year": 2026,
    "task_type": "short_answer", "condition_html": "<p>Условие с <strong>форматированием</strong></p>",
    "materials": [{"name": "Дополнение", "url": "/api/v1/teacher/task-versions/51/materials/9"}],
}
ATTEMPT = {"id": 13, "assignment_id": 8, "attempt_no": 2, "status": "submitted", "result_published_at": None}


@override_settings(ALLOWED_HOSTS=["testserver"])
class RedesignTests(SimpleTestCase):
    def setUp(self):
        self.client.cookies["go_session"] = "test-token"

    @patch("backend_client.get_json")
    def test_bank_displays_original_condition_and_materials_without_exposing_answers(self, api):
        api.side_effect = [TEACHER, {"tasks": [BANK_TASK | {"answer": "private-key"}], "next_before_id": None}]
        response = self.client.get("/teacher/bank/?subject=math&task_number=12")
        self.assertContains(response, "<strong>форматированием</strong>", html=True)
        self.assertContains(response, "ID 42")
        self.assertContains(response, BANK_TASK["materials"][0]["url"])
        self.assertNotContains(response, "private-key")
        self.assertEqual(api.call_args.args[:2], ("/api/v1/teacher/tasks?view=catalog&subject=math&task_number=12&limit=20&sort=number", "test-token"))

    @patch("backend_client.get_json")
    def test_bank_links_next_page_with_the_same_filters(self, api):
        api.side_effect = [TEACHER, {"tasks": [BANK_TASK], "next_before_id": 42}]
        response = self.client.get("/teacher/bank/?subject=math&task_number=12&limit=1")
        self.assertContains(response, '?subject=math&amp;task_number=12&amp;limit=1&amp;sort=number&amp;before_id=42')
        self.assertContains(response, "Следующие задания")

    @patch("backend_client.get_json")
    def test_bank_queries_exact_id_against_go_catalog(self, api):
        api.side_effect = [TEACHER, {"tasks": [BANK_TASK], "next_before_id": None}]
        response = self.client.get("/teacher/bank/?id=42")
        self.assertContains(response, "ID 42")
        api.assert_called_with("/api/v1/teacher/tasks?view=catalog&limit=20&id=42&sort=number", "test-token")
        self.assertNotContains(response, "Следующие задания")

    @patch("backend_client.get_json", return_value={"id": 19})
    def test_bank_creates_a_draft_via_go_for_selected_versions(self, api):
        response = self.client.post("/teacher/bank/", {"task": ["51:math", "18:math"]})
        self.assertRedirects(response, "/teacher/builder/?draft=19", fetch_redirect_response=False)
        self.assertEqual(api.call_args, call("/api/v1/teacher/worksheets/draft", "test-token", "POST", {
            "title": "Новый вариант", "subject": "math", "max_attempts": 1, "expected_revision": 0,
            "items": [{"task_version_id": n, "max_score": "1.00"} for n in (51, 18)],
        }))

    @patch("backend_client.get_json", return_value={"id": 19})
    def test_bank_picker_gets_json_confirmation_with_versions_in_selection_order(self, api):
        response = self.client.post("/teacher/bank/", {"task": ["51:math", "18:math", "51:math"]},
                                    headers={"Accept": "application/json"})
        self.assertEqual(response.status_code, 201)
        self.assertEqual(response.json(), {"draft_url": "/teacher/builder/?draft=19"})
        self.assertEqual(api.call_args.args[3]["items"], [
            {"task_version_id": 51, "max_score": "1.00"},
            {"task_version_id": 18, "max_score": "1.00"},
        ])

    @patch("backend_client.get_json", side_effect=BackendError(409, "Версия недоступна"))
    def test_bank_picker_gets_retryable_error_without_a_redirect(self, api):
        response = self.client.post("/teacher/bank/", {"task": ["51:math"]},
                                    headers={"Accept": "application/json"})
        self.assertEqual(response.status_code, 409)
        self.assertEqual(response.json(), {"error": "Версия недоступна"})
        api.assert_called_once()

    @patch("backend_client.get_json", return_value=STUDENT)
    def test_student_cannot_fetch_teacher_bank(self, api):
        response = self.client.get("/teacher/bank/")
        self.assertEqual(response.status_code, 403)
        api.assert_called_once_with("/api/v1/me", "test-token")

    @patch("backend_client.get_json")
    def test_teacher_review_displays_and_updates_a_submitted_answer(self, api):
        api.side_effect = [
            TEACHER, ATTEMPT, {"worksheet_title": "Алгебра"},
            [{"worksheet_item_id": 7, "position": 1, "text": "Мой ответ", "answer_revision": 3,
              "grade_status": "auto", "is_correct": False, "score": "0.00"}],
        ]
        response = self.client.get("/teacher/reviews/13/?item=7")
        self.assertContains(response, "Мой ответ")
        self.assertContains(response, "Неверно")
        self.assertContains(response, 'name="revision" value="3"')
        api.side_effect = None
        api.return_value = {"ok": True}
        response = self.client.post("/teacher/reviews/13/answers/7/", {
            "action": "review", "revision": "3", "score": "0.5", "comment": "Проверь вычисления",
        })
        self.assertEqual(response.status_code, 302)
        api.assert_called_with("/api/v1/attempts/13/answers/7/review", "test-token", "POST", {
            "revision": 3, "score": "0.5", "comment": "Проверь вычисления",
        })

    @patch("backend_client.get_json")
    def test_student_sees_result_only_after_publication(self, api):
        answer = {"position": 1, "answer_text": "Мой ответ", "content": "Условие",
                  "result": {"is_correct": False, "score": "0", "comment": "Скрытый комментарий"}}
        for attempt in (ATTEMPT, ATTEMPT | {"status": "reviewed", "result_published_at": "2026-11-28T09:00:00Z"}):
            with self.subTest(status=attempt["status"]):
                api.side_effect = [STUDENT, attempt, {"worksheet_title": "Алгебра"}, [answer]]
                response = self.client.get("/student/attempts/13/result/")
                self.assertContains(response, "Мой ответ")
                if attempt["result_published_at"]:
                    self.assertContains(response, "Скрытый комментарий")
                else:
                    self.assertNotContains(response, "Скрытый комментарий")

    @patch("backend_client.get_json")
    def test_remember_me_is_a_cookie_preference(self, api):
        for check in ("", "on"):
            api.side_effect = [{"token": "server-token"}, TEACHER]
            response = self.client.post("/login/", {"email": "lev@example.test", "password": "password", "remember": check})
            self.assertEqual(response["Location"], "/teacher/")
            cookie = response.cookies["go_session"]
            self.assertEqual(str(cookie["max-age"]), "86400" if check else "")
            self.assertTrue(cookie["httponly"])

    @patch("backend_client.get_json")
    def test_teacher_overview_uses_real_roster_totals(self, api):
        api.side_effect = [TEACHER, {"total": 24, "active_count": 20}, [],
                           {"pending": 7, "activity": [{"day": "2026-11-30", "count": 3}]}]
        response = self.client.get("/teacher/")
        self.assertContains(response, "24")
        self.assertContains(response, "20 активных")
        self.assertContains(response, "К проверке")
        self.assertContains(response, "Активность учеников")
        self.assertContains(response, "Ближайшие занятия")
        self.assertNotContains(response, 'href="/teacher/groups/"')
        self.assertNotContains(response, 'href="/teacher/workspace/"')

    @patch("backend_client.get_private_photo", create=True, return_value=(b"image", "image/png"))
    def test_photo_is_relayed_using_the_session_without_public_caching(self, api):
        name = "a" * 64 + ".png"
        response = self.client.get(f"/attempts/13/answers/7/photos/{name}/")
        self.assertEqual(response.status_code, 200)
        self.assertEqual(response.content, b"image")
        self.assertEqual(response["Cache-Control"], "no-store")
        api.assert_called_once_with(f"/api/v1/attempts/13/answers/7/photos/{name}", "test-token")

    @patch("backend_client.get_json")
    def test_assignment_forwards_feedback_mode_to_both_go_endpoints(self, api):
        key = "34a09dc1-32de-499a-aef4-33a373890123"
        for recipient, route, target in (("student:6", "", "student_id"), ("group:6", "/group", "group_id")):
            with self.subTest(recipient=recipient):
                api.return_value = {"id": 29} if not route else [{"id": 29}]
                response = self.client.post("/teacher/assignments/issue/", {
                    "worksheet_id": 8, "recipient": recipient, "distribution": key, "feedback_mode": "immediate",
                })
                self.assertEqual(response.status_code, 302)
                api.assert_called_with("/api/v1/teacher/assignments" + route, "test-token", "POST", {
                    "worksheet_id": 8, target: 6, "distribution": key, "feedback_mode": "immediate",
                })

    @patch("backend_client.get_json")
    def test_immediate_short_answer_feedback_does_not_show_teacher_comments(self, api):
        answer = {"position": 1, "answer_text": "Мой ответ", "max_score": "1",
                  "result": {"is_correct": False, "score": "0", "comment": "Скрытый комментарий"}}
        api.side_effect = [STUDENT, ATTEMPT, {"worksheet_title": "Алгебра", "feedback_mode": "immediate"}, [answer]]
        response = self.client.get("/student/attempts/13/result/")
        self.assertContains(response, "Есть ошибка")
        self.assertNotContains(response, "Скрытый комментарий")

    @patch("backend_client.get_json")
    def test_teacher_can_see_reference_answer(self, api):
        answer = {"worksheet_item_id": 7, "position": 1, "text": "Мой ответ", "answer_revision": 3,
                  "expected_answer": "Эталон из снимка", "can_auto_grade": False, "grade_status": "pending"}
        api.side_effect = [TEACHER, ATTEMPT, {"worksheet_title": "Алгебра"}, [answer]]
        response = self.client.get("/teacher/reviews/13/?item=7")
        self.assertContains(response, "Эталон из снимка")
        self.assertNotContains(response, 'value="auto-grade"')
