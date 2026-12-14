from unittest.mock import patch

from django.test import Client, SimpleTestCase, override_settings

from backend_client import BackendError


@override_settings(ALLOWED_HOSTS=["testserver"])
class HomeworkTests(SimpleTestCase):
    def setUp(self):
        self.client.cookies["edtech_tz"]="Europe/Moscow"
        self.client.cookies["go_session"] = "session"

    @patch("backend_client.get_json")
    def test_assignment_tasks_open_original_condition_inside_selected_work(self, api):
        api.side_effect = [
            {"id": 2, "role": "teacher"},
            {"total": 1, "rows": [{"id": 8, "student_id": 5, "worksheet_id": 3,
                                    "worksheet_title": "Уравнения", "status": "active"}]},
            {"students": [{"id": 5, "name": "Анна"}]},
            {"tasks": [{"task_version_id": 4, "position": 1, "condition_html": "<p>Полное условие</p>"}]},
        ]
        response = self.client.get("/teacher/assignments/?assignment=8&tab=active&section=tasks")
        self.assertContains(response, "Полное условие")
        self.assertContains(response, 'href="/teacher/builder/?worksheet=3"')
        api.assert_called_with("/api/v1/teacher/worksheets/3/draft?view=editor", "session")

    @patch("backend_client.get_json")
    def test_reminder_resubmission_keeps_operation_id(self, api):
        operation = "6383d3f0-7783-4806-a4b3-e7d9d4c75318"
        path = "/teacher/assignments/8/manage/"
        form = {"action": "remind", "operation_id": operation}
        api.side_effect = [BackendError(503, "Go backend недоступен"), {"sent": True}]
        self.assertEqual(self.client.post(path, form).status_code, 503)
        self.assertEqual(self.client.post(path, form).status_code, 302)
        self.assertEqual([call.args for call in api.call_args_list], [
            ("/api/v1/assignments/8/remind", "session", "POST", {"operation_id": operation}),
        ] * 2)

    @patch("backend_client.get_json")
    def test_submitted_attempt_uses_result_and_new_attempt_actions(self, api):
        api.side_effect = [
            {"id": 5, "role": "student"},
            [{"id": 8, "student_id": 5, "worksheet_title": "Диагностика", "max_attempts": 2,
              "status": "active", "attempt_status": "submitted", "feedback_mode": "immediate"}],
            [{"id": 17, "attempt_no": 1, "status": "submitted"}],
            [{"position": 1, "answer_text": "42"}, {"position": 2, "answer_text": ""}],
        ]
        page = self.client.get("/student/assignments/?assignment=8")
        self.assertContains(page, 'href="/student/attempts/17/result/"')
        self.assertContains(page, "Открыть автопроверку")
        self.assertContains(page, "Начать новую попытку")
        self.assertNotContains(page, "Продолжить решение")
        self.assertContains(page, 'aria-label="Задание 1, ответ сохранён"')
        self.assertContains(page, 'aria-label="Задание 2, без ответа"')

    @patch("backend_client.get_json")
    def test_expired_active_homework_can_still_be_started(self, api):
        api.side_effect = [
            {"id": 5, "role": "student"},
            [{"id": 8, "student_id": 5, "worksheet_title": "Просроченная работа",
              "status": "active", "due_at": "2025-01-01T10:00:00Z"}],
            [],
        ]
        response = self.client.get("/student/assignments/?assignment=8")
        self.assertContains(response, 'action="/student/assignments/8/start/"')
        self.assertContains(response, "Сдача будет отмечена как поздняя")

    @patch("backend_client.get_json")
    def test_review_queue_uses_the_homework_page_without_loading_the_old_list(self, api):
        api.side_effect = [
            {"id": 2, "role": "teacher"},
            {"total": 1, "next_before_id": None, "rows": [
                {"id": 12, "student_id": 5, "worksheet_title": "Графики", "status": "active",
                 "attempt_status": "submitted", "attempt_id": 61},
            ]},
            {"students": [{"id": 5, "name": "Маша"}]},
        ]
        response = self.client.get("/teacher/assignments/?tab=review")
        self.assertContains(response, "/teacher/reviews/61/?tab=review")
        self.assertEqual(response.context["active_page"], "reviews")
        self.assertNotContains(response, "Используется базовый список выданных работ")
        self.assertEqual([call.args[0] for call in api.call_args_list], [
            "/api/v1/me", "/api/v1/teacher/homework?limit=20&tab=review", "/api/v1/teacher/students?q=&status=all",
        ])

    @patch("backend_client.get_json")
    def test_homework_error_is_not_replaced_by_the_old_list(self, api):
        api.side_effect = [{"id": 2, "role": "teacher"}, BackendError(503, "Ошибка сервера")]
        response = self.client.get("/teacher/assignments/")
        self.assertEqual(response.status_code, 503)
        self.assertEqual(api.call_count, 2)

    @patch("backend_client.get_teacher_groups", return_value={"groups": []})
    @patch("backend_client.get_teacher_students", return_value={"students": [{"id": 7, "name": "Анна"}]})
    @patch("backend_client.get_json")
    def test_issue_form_renders_with_and_without_preselected_variant(self, api, _students, _groups):
        worksheet = {"id": 3, "title": "Пробный вариант", "status": "published"}
        responses = {
            "/api/v1/me": {"id": 1, "role": "teacher"},
            "/api/v1/teacher/worksheets/3": worksheet,
            "/api/v1/teacher/worksheets?status=published&limit=100": {"worksheets": [worksheet]},
        }
        api.side_effect = lambda path, *_args: responses[path]
        for query in ("?new=1", "?new=1&worksheet=3&recipient=student:7"):
            with self.subTest(query=query):
                response = self.client.get("/teacher/assignments/" + query)
                self.assertContains(response, 'id="assignment-issue"')
                self.assertContains(response, 'href="/teacher/assignments/"')
                if "worksheet" in query:
                    self.assertContains(response, 'value="student:7" selected')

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
            {"total": 1, "rows": [{"id": 8, "student_id": 5, "worksheet_title": "Уравнения", "status": "active",
                                  "distribution_id": "delivery", "progress": {"total": 3, "saved": 2}}]},
            {"students": [{"id": 5, "name": "Маша", "initials": "М"}]},
            {"total": 1, "rows": [{"id": 8, "student_id": 5, "worksheet_title": "Уравнения", "status": "active",
                                  "distribution_id": "delivery", "progress": {"total": 3, "saved": 2}}]},
            [{"id": 13, "status": "draft", "attempt_no": 1, "started_at": "2026-11-29T22:15:00Z"}],
        ]
        response = self.client.get("/teacher/assignments/?assignment=8")
        self.assertContains(response, "Сохранено ответов: 2 из 3")
        self.assertContains(response, "67%")
        self.assertContains(response, "Начата попытка")
        self.assertContains(response, "30.11.2026, 01:15")
        api.assert_called_with("/api/v1/assignments/8/attempts", "session")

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
            {"total": 20, "rows": [
                {"id": i, "student_id": 5, "worksheet_title": f"Вариант {i}", "status": "active",
                 "progress": {"saved": 1, "total": 3} if i == 30 else None}
                for i in range(30, 10, -1)
            ]},
            {"students": [{"id": 5, "name": "Маша", "initials": "М"}]},
            {"total": 15}, {"total": 4}, {"counts": {"draft": 2}},
        ]
        response = self.client.get("/teacher/assignments/?tab=active&student=5")
        self.assertContains(response, "Сохранено ответов: 1 из 3")
        self.assertContains(response, "Ещё не начато")
        self.assertContains(response, "Открыть работу")
        self.assertNotContains(response, "Следующие работы")
        api.assert_any_call("/api/v1/teacher/homework?limit=20&tab=active&student_id=5", "session")

    @patch("backend_client.get_json")
    def test_delivery_recipient_has_progress_and_lookahead_is_not_shown(self, api):
        api.side_effect = [
            {"id": 2, "role": "teacher"},
            {"total": 42, "next_before_id": 30, "rows": [
                {
                    "id": i, "student_id": 5, "worksheet_title": f"Вариант {i}",
                    "distribution_id": "34a09dc1-32de-499a-aef4-33a373890123", "status": "active",
                    "progress": {"saved": 2, "total": 3},
                }
                for i in range(30, 9, -1)
            ]},
            {"students": [{"id": 5, "name": "Маша", "initials": "М"}]},
            {"total": 31}, {"total": 11}, {"counts": {"draft": 2}},
        ]
        response = self.client.get("/teacher/assignments/?before_id=40")
        self.assertContains(response, "Всего выдач: 42")
        self.assertContains(response, "Получателей: 21")
        self.assertContains(response, "Сохранено ответов: 2 из 3")
        self.assertContains(response, "/teacher/assignments/?assignment=10")
        self.assertContains(response, "before_id=30")
        api.assert_any_call("/api/v1/teacher/homework?limit=20&tab=deliveries&before_id=40", "session")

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
            {"rows": [{"id": 8, "student_id": 5, "worksheet_title": "Уравнения", "status": "active",
                       "attempt_id":14, "attempt_status":"submitted", "submitted_at":"2026-12-11T12:00:00Z"}], "total":8},
            {"students": [{"id": 5, "name": "Маша", "initials": "М"}]},
            [{"id": 13, "status": "draft", "attempt_no": 1}, {"id": 14, "status": "submitted", "attempt_no": 2}],
        ]
        response = self.client.get("/teacher/reviews/?assignment=8&tab=review&student=5&sort=oldest&before_id=10")
        self.assertEqual(len(response.context["assignments"]),1)
        self.assertEqual(response.context["homework_total"],8)
        self.assertContains(response, '/teacher/reviews/14/?sort=oldest&amp;tab=review&amp;student=5&amp;before_id=10')
        self.assertNotContains(response, "/solve/?attempt=13")
        self.assertNotContains(response, "Не указана")
        api.assert_any_call("/api/v1/teacher/homework?limit=20&tab=review&student_id=5&sort=oldest&before_id=10", "session")
        self.assertFalse(any("/teacher/assignments?" in c.args[0] for c in api.call_args_list))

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
            [],
        ]
        response = self.client.get("/student/calendar/?week=2026-12-01")
        self.assertContains(response, "Граница недели")
        self.assertContains(response, "01:15")
        self.assertContains(response, "/student/assignments/?assignment=8")
        self.assertContains(response, "?week=2026-11-23")
        self.assertNotContains(response, "Отозванная работа")
        self.assertNotContains(response, "Вне недели")
        self.assertEqual(response["Cache-Control"], "no-store")
        api.assert_any_call("/api/v1/student/assignments?limit=100", "session")

    @patch("backend_client.get_json")
    def test_calendar_rejects_a_different_role_before_loading_deadlines(self, api):
        api.return_value = {"id": 5, "role": "student"}
        response = self.client.get("/teacher/calendar/")
        self.assertEqual(response.status_code, 403)
        api.assert_called_once_with("/api/v1/me", "session")

    @patch("backend_client.get_json")
    def test_direct_link_loads_all_recipients_outside_the_list_page(self, api):
        key = "34a09dc1-32de-499a-aef4-33a373890123"
        recipients = [
            {"id": 8, "student_id": 5, "worksheet_title": "Групповые графики", "status": "active",
             "distribution_id": key, "due_at": "2030-12-20T15:00:00Z", "attempt_status": "draft", "attempt_id": 13,
             "progress": {"saved": 0, "total": 2}, "can_remind": True},
            {"id": 9, "student_id": 6, "worksheet_title": "Групповые графики", "status": "active",
             "distribution_id": key, "due_at": "2030-12-21T15:00:00Z", "attempt_status": "submitted", "attempt_id": 14,
             "progress": {"saved": 1, "total": 2}, "can_remind": False},
        ]
        data = {
            "/api/v1/me": {"id": 2, "role": "teacher"},
            "/api/v1/teacher/homework?limit=20&tab=deliveries": {"total": 100, "rows": []},
            "/api/v1/teacher/students?q=&status=all": {"students": [{"id": 5, "name": "Маша"}, {"id": 6, "name": "Петя"}]},
            "/api/v1/assignments/8": recipients[0],
            "/api/v1/teacher/homework?distribution_id=" + key: {"total": 1, "rows": recipients},
            "/api/v1/assignments/8/attempts": [{"id": 13, "status": "draft", "attempt_no": 1}],
        }
        api.side_effect = lambda path, token: data[path]
        response = self.client.get("/teacher/assignments/?assignment=8")
        self.assertContains(response, "2</strong> ученика")
        self.assertContains(response, "Сдано 1 из 2")
        self.assertContains(response, "Разные сроки")
        self.assertContains(response, "Маша")
        self.assertContains(response, "Петя")
        self.assertContains(response, 'data-open-dialog="remind-8"')
        self.assertContains(response, 'name="operation_id"')
        self.assertNotContains(response, 'data-open-dialog="remind-9"')
        self.assertContains(response, "20.12.2030, 18:00")
        self.assertContains(response, "21.12.2030, 18:00")
        self.assertEqual(response["Cache-Control"], "no-store")

    @patch("backend_client.get_json")
    def test_lesson_filter_is_sent_to_go_before_pagination(self, api):
        data = {
            "/api/v1/me": {"id": 2, "role": "teacher"},
            "/api/v1/teacher/homework?limit=20&tab=lesson&before_id=30": {
                "total": 1, "rows": [{"id": 8, "student_id": 5, "lesson_id": 99, "worksheet_title": "Начатый черновик",
                                      "status": "active", "attempt_status": "draft", "attempt_id": 13}],
            },
            "/api/v1/teacher/students?q=&status=all": {"students": [{"id": 5, "name": "Маша"}]},
        }
        api.side_effect = lambda path, token: data[path]
        response = self.client.get("/teacher/reviews/?tab=lesson&before_id=30")
        self.assertContains(response, "Начатый черновик")
        self.assertContains(response, "/teacher/lessons/99/?student=5")
        self.assertNotContains(response, "/solve/?attempt=13")
        api.assert_any_call("/api/v1/teacher/homework?limit=20&tab=lesson&before_id=30", "session")
