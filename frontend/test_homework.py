from unittest.mock import patch

from django.test import Client, SimpleTestCase, override_settings


@override_settings(ALLOWED_HOSTS=["testserver"])
class HomeworkTests(SimpleTestCase):
    def setUp(self):
        self.client.cookies["go_session"] = "session"

    @patch("backend_client.get_json")
    def test_issue_forwards_deadline_in_moscow_time(self, api):
        api.return_value = {"id": 8}
        response = self.client.post("/teacher/assignments/issue/", {
            "worksheet_id": 3, "recipient": "student:7", "feedback_mode": "immediate",
            "distribution": "34a09dc1-32de-499a-aef4-33a373890123", "due_at": "2026-12-20T18:00",
        })
        self.assertEqual(response.status_code, 302)
        self.assertEqual(api.call_args.args[3]["due_at"], "2026-12-20T18:00:00+03:00")

    @patch("backend_client.get_json")
    def test_deadline_and_withdrawal_use_go_assignment_actions(self, api):
        for data, action, payload in (
            ({"action": "deadline", "due_at": ""}, "deadline", {"due_at": None}),
            ({"action": "deadline", "due_at": "2026-12-20T18:00"}, "deadline", {"due_at": "2026-12-20T18:00:00+03:00"}),
            ({"action": "withdraw"}, "status", {"status": "cancelled"}),
        ):
            with self.subTest(data=data):
                response = self.client.post("/teacher/assignments/8/manage/", data)
                self.assertRedirects(response, "/teacher/assignments/?assignment=8", fetch_redirect_response=False)
                api.assert_called_with(f"/api/v1/assignments/8/{action}", "session", "PUT", payload)
        api.reset_mock()
        response = self.client.post("/teacher/assignments/8/manage/", {"action": "deadline", "due_at": "invalid"})
        self.assertEqual(response.status_code, 400)
        api.assert_not_called()

    @patch("backend_client.get_json")
    def test_teacher_shares_invitation_and_student_accepts_code(self, api):
        code = "a" * 64
        api.return_value = {"token": code}
        response = self.client.post("/teacher/students/invite/")
        self.assertContains(response, code)
        self.assertEqual(response["Cache-Control"], "no-store")
        self.assertEqual(api.call_args.args[:3], ("/api/v1/teacher/invitations", "session", "POST"))
        response = self.client.post("/student/invitations/accept/", {"token": f" {code} "})
        self.assertRedirects(response, "/student/assignments/", fetch_redirect_response=False)
        api.assert_called_with("/api/v1/invitations/accept", "session", "POST", {"token": code})

    def test_photo_upload_requires_csrf(self):
        response = Client(enforce_csrf_checks=True).post(
            "/solve/attempt/13/answer/7/photo/?expected_revision=2", b"image", content_type="image/png",
        )
        self.assertEqual(response.status_code, 403)

    @patch("backend_client.post_private_photo", create=True)
    def test_photo_upload_forwards_raw_image_and_revision(self, api):
        api.return_value = {"filename": "a" * 64 + ".png", "answer_revision": 3}
        response = self.client.post(
            "/solve/attempt/13/answer/7/photo/?expected_revision=2", b"image", content_type="image/png",
        )
        self.assertEqual(response.json()["answer_revision"], 3)
        api.assert_called_once_with("/api/v1/attempts/13/answers/7/photos?expected_revision=2", "session", b"image")

    @patch("backend_client.get_json")
    def test_refresh_keeps_private_photos_attached_to_each_task(self, api):
        name = "a" * 64 + ".png"
        api.side_effect = [
            {"id": 13, "title": "Пробная", "can_answer": True, "tasks": [{"id": 7}]},
            [{"worksheet_item_id": 7, "answer_data": {"photos": [name, "invalid.png"]}}],
        ]
        response = self.client.get("/solve/?attempt=13")
        self.assertEqual(response.context["variant"]["tasks"][0]["photo_urls"], [f"/attempts/13/answers/7/photos/{name}/"])

    @patch("backend_client.get_json")
    def test_teacher_sees_saved_progress_for_the_selected_attempt(self, api):
        api.side_effect = [
            {"id": 2, "role": "teacher"},
            [{"id": 8, "student_id": 5, "worksheet_title": "Уравнения", "status": "active"}],
            {"students": [{"id": 5, "name": "Маша", "initials": "М"}]},
            [{"id": 13, "status": "draft", "attempt_no": 1}],
            [{"live_state": -1}, {"live_state": None}, {"live_state": 1}],
        ]
        response = self.client.get("/teacher/assignments/?assignment=8")
        self.assertContains(response, "Сохранено ответов: 2 из 3")
        api.assert_called_with("/api/v1/attempts/13/answers", "session")

    @patch("backend_client.get_json")
    def test_manage_preserves_homework_tab_student_and_cursor(self, api):
        response = self.client.post(
            "/teacher/assignments/8/manage/?tab=active&student=5&before_id=30",
            {"action": "deadline", "due_at": "2026-12-20T18:00"},
        )
        self.assertRedirects(
            response, "/teacher/assignments/?assignment=8&tab=active&student=5&before_id=30",
            fetch_redirect_response=False,
        )
        api.assert_called_once_with(
            "/api/v1/assignments/8/deadline", "session", "PUT", {"due_at": "2026-12-20T18:00:00+03:00"},
        )

    @patch("backend_client.get_json")
    def test_active_actions_stay_in_view_and_pagination_has_no_false_next_page(self, api):
        api.side_effect = [
            {"id": 2, "role": "teacher"},
            [
                {"id": i, "student_id": 5, "worksheet_title": f"Вариант {i}", "status": "active"}
                for i in range(30, 10, -1)
            ],
            {"students": [{"id": 5, "name": "Маша", "initials": "М"}]},
        ]
        response = self.client.get("/teacher/assignments/?tab=active&student=5")
        self.assertContains(response, "Прогресс")
        self.assertContains(response, 'data-progress-url="/teacher/assignments/30/progress/"')
        self.assertContains(response, "Открыть работу")
        self.assertNotContains(response, "Следующие работы")
        api.assert_any_call("/api/v1/teacher/assignments?limit=21", "session")

    @patch("backend_client.get_json")
    def test_delivery_recipient_has_progress_and_lookahead_is_not_shown(self, api):
        api.side_effect = [
            {"id": 2, "role": "teacher"},
            [
                {
                    "id": i, "student_id": 5, "worksheet_title": f"Вариант {i}",
                    "distribution_id": "34a09dc1-32de-499a-aef4-33a373890123", "status": "active",
                }
                for i in range(30, 9, -1)
            ],
            {"students": [{"id": 5, "name": "Маша", "initials": "М"}]},
        ]
        response = self.client.get("/teacher/assignments/?before_id=40")
        self.assertContains(response, "На этой странице: 20")
        self.assertContains(response, 'data-progress-url="/teacher/assignments/11/progress/"')
        self.assertContains(response, "before_id=11")
        self.assertNotContains(response, "/teacher/assignments/10/progress/")
        api.assert_any_call("/api/v1/teacher/assignments?limit=21&before_id=40", "session")

    @patch("backend_client.get_json")
    def test_student_can_open_a_previous_page_of_works(self, api):
        api.side_effect = [
            {"id": 5, "role": "student"},
            [
                {"id": i, "student_id": 5, "worksheet_title": f"Вариант {i}", "status": "active"}
                for i in range(29, 8, -1)
            ],
        ]
        response = self.client.get("/student/assignments/?before_id=30")
        self.assertContains(response, '/student/assignments/?assignment=10&amp;before_id=30')
        self.assertContains(response, '/student/assignments/?before_id=10')
        self.assertNotContains(response, "Вариант 9")
        api.assert_any_call("/api/v1/student/assignments?limit=21&before_id=30", "session")

    @patch("backend_client.get_json")
    def test_review_page_keeps_cursor_and_opens_only_submitted_attempts(self, api):
        api.side_effect = [
            {"id": 2, "role": "teacher"},
            [{"id": 8, "student_id": 5, "worksheet_title": "Уравнения", "status": "active"}],
            {"students": [{"id": 5, "name": "Маша", "initials": "М"}]},
            [{"id": 13, "status": "draft", "attempt_no": 1}, {"id": 14, "status": "submitted", "attempt_no": 2}],
        ]
        response = self.client.get("/teacher/reviews/?assignment=8&before_id=10")
        self.assertContains(response, "/teacher/reviews/?assignment=8&amp;before_id=10")
        self.assertContains(response, "/teacher/reviews/14/")
        self.assertNotContains(response, "/solve/?attempt=13")
        api.assert_any_call("/api/v1/teacher/assignments?limit=21&before_id=10", "session")

    @patch("backend_client.get_json")
    def test_calendar_shows_the_students_moscow_deadlines_for_the_selected_week(self, api):
        api.side_effect = [
            {"id": 5, "role": "student"},
            [
                {"id": 8, "student_id": 5, "worksheet_title": "Граница недели", "status": "active",
                 "due_at": "2026-11-29T22:15:00Z"},
                {"id": 9, "student_id": 5, "worksheet_title": "Отозванная работа", "status": "cancelled",
                 "due_at": "2026-11-30T07:00:00Z"},
                {"id": 10, "student_id": 5, "worksheet_title": "Вне недели", "status": "active",
                 "due_at": "2026-11-29T20:15:00Z"},
            ],
        ]
        response = self.client.get("/student/calendar/?week=2026-12-01")
        self.assertContains(response, "Граница недели")
        self.assertContains(response, "01:15")
        self.assertContains(response, "/student/assignments/?assignment=8")
        self.assertContains(response, "?week=2026-11-23")
        self.assertNotContains(response, "Отозванная работа")
        self.assertNotContains(response, "Вне недели")
        self.assertEqual(response["Cache-Control"], "no-store")
        api.assert_called_with("/api/v1/student/assignments?limit=100", "session")

    @patch("backend_client.get_json")
    def test_calendar_rejects_a_different_role_before_loading_deadlines(self, api):
        api.return_value = {"id": 5, "role": "student"}
        response = self.client.get("/teacher/calendar/")
        self.assertEqual(response.status_code, 403)
        api.assert_called_once_with("/api/v1/me", "session")
