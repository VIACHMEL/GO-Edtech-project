from unittest.mock import patch

from django.test import SimpleTestCase, override_settings

from backend_client import BackendError


@override_settings(ALLOWED_HOSTS=["testserver"])
class HistoryTests(SimpleTestCase):
    def setUp(self):
        self.client.cookies["edtech_tz"]="Europe/Moscow"
        self.client.cookies["go_session"] = "session"

    @patch("backend_client.get_json")
    def test_student_history_keeps_period_totals_on_the_next_page(self, api):
        data = {
            "/api/v1/me": {"id": 5, "role": "student"},
            "/api/v1/results/summary?from=2026-11-29&to=2026-11-29&cursor=older": {
                "summary": {"count": 52, "score": "76.00", "maximum": "100.00", "percent": 76},
                "history": [{"id": 11, "title": "Работа с давним назначением", "attempt_no": 1,
                             "submitted_at": "2026-11-28T22:00:00Z", "score": "0.50",
                             "maximum": "1.00", "percent": 50}],
                "recent": [{"id": 12, "title": "Свежая работа", "attempt_no": 2,
                            "submitted_at": "2026-11-29T10:00:00Z", "score": "1.00",
                            "maximum": "2.00", "percent": 50}],
                "by_student": [],
                "by_task_number": [
                    {"subject": "math", "exam_type": "oge", "task_number": 5, "count": 2,
                     "score": "1.00", "maximum": "2.00", "percent": 50},
                    {"subject": "math", "exam_type": "", "task_number": None, "count": 1,
                     "score": "1.00", "maximum": "1.00", "percent": 100},
                ],
                "next_cursor": "even-older",
            },
        }
        api.side_effect = lambda path, token: data[path]
        response = self.client.get("/student/statistics/?from=2026-11-29&to=2026-11-29&cursor=older")
        self.assertEqual(response.context["summary"]["count"], 52)
        self.assertEqual(response.context["summary"]["percent"], 76)
        self.assertNotContains(response, "/student/attempts/12/result/")
        self.assertContains(response, "/student/attempts/11/result/")
        self.assertContains(response, "29.11.2026 · 01:00")
        self.assertContains(response, "Опубликовано попыток за период · 52")
        self.assertContains(response, 'value="50" aria-label="Доля набранных баллов"')
        self.assertContains(response, '?from=2026-11-29&amp;to=2026-11-29&amp;stat_view=topics')
        self.assertContains(response, '?from=2026-11-29&amp;to=2026-11-29&amp;stat_view=works&amp;cursor=even-older')
        self.assertContains(response, 'href="/student/" aria-label="Lentium — главная кабинета"')
        self.assertContains(response, 'href="?stat_view=works&amp;period=all">За всё время</a>')
        self.assertEqual(api.call_count, 2)

    @patch("backend_client.get_json")
    def test_teacher_statistics_passes_student_filter_to_go(self, api):
        data = {
            "/api/v1/me": {"id": 2, "role": "teacher"},
            "/api/v1/teacher/students?q=&status=all": {"students": [{"id": 5, "name": "Анна"}]},
            "/api/v1/results/summary?student_id=5": {
                "summary": {"count": 0, "score": "0.00", "maximum": "0.00", "percent": None},
                "history": [], "recent": [], "by_student": [], "by_task_number": [], "next_cursor": "",
            },
        }
        api.side_effect = lambda path, token: data[path]
        response = self.client.get("/teacher/statistics/?student=5")
        self.assertContains(response, 'value="5" selected>Анна')
        self.assertContains(response, "За выбранный период нет опубликованных попыток.")
        self.assertEqual(api.call_count, 3)

    @patch("backend_client.get_json")
    def test_statistics_task_breakdown_keeps_scope_and_shows_late_attempts(self, api):
        date_scope = "/api/v1/results/summary?from=2026-11-29&to=2026-12-03"
        responses = {
            "/api/v1/me": {"id": 2, "role": "teacher"},
            "/api/v1/teacher/students?q=&status=all": {"students": [{"id": 5, "name": "Анна"}]},
            date_scope: {
                "summary": {"count": 4, "score": "5.00", "maximum": "10.00", "percent": 50},
                "history": [], "recent": [], "next_cursor": "", "timed": 3, "on_time": 2,
                "by_student": [{"student_id": 5, "student_name": "Анна", "count": 4,
                                "score": "5.00", "maximum": "10.00", "percent": 50}],
                "by_task_number": [
                    {"subject": "math", "exam_type": "oge", "task_number": n, "count": 2,
                     "score": "1.00", "maximum": "2.00", "percent": 50} for n in (5, 6)
                ],
            },
        }
        api.side_effect = lambda path, token: responses[path]
        response = self.client.get("/teacher/statistics/?from=2026-11-29&to=2026-12-03&number=5")
        self.assertEqual(response.context["summary"]["count"], 4)
        self.assertEqual([row["task_number"] for row in response.context["task_number_results"]], [5])
        self.assertEqual(response.context["late"], 1)
        self.assertContains(response, "Сдано с опозданием")
        self.assertContains(response, "/teacher/statistics/?from=2026-11-29&amp;to=2026-12-03&amp;student=5&amp;number=5")
        api.assert_any_call(date_scope, "session")

    @patch("backend_client.get_json")
    def test_correction_copies_only_selected_errors_from_pinned_items_in_source_order(self, api):
        api.side_effect = [
            {"id": 2, "role": "teacher"},
            {"id": 9, "worksheet_id": 3, "assignment_id": 4, "status": "reviewed",
             "result_published_at": "2026-11-29T12:00:00Z"},
            {"id": 4, "student_id": 5},
            [{"worksheet_item_id": 50, "is_correct": False}, {"worksheet_item_id": 51, "is_correct": True},
             {"worksheet_item_id": 52, "is_correct": False}],
            {"subject": "math", "title": "Дроби", "items": [
                {"id": 50, "position": 1, "task_version_id": 150, "max_score": "1.00", "settings": {}},
                {"id": 51, "position": 2, "task_version_id": 151, "max_score": "2.00", "settings": {}},
                {"id": 52, "position": 3, "task_version_id": 152, "max_score": "3.00", "settings": {"hint": True}},
            ]},
            {"id": 18},
        ]
        response = self.client.post("/teacher/reviews/9/correction/", {"item": ["52", "50"]})
        self.assertRedirects(response, "/teacher/builder/?draft=18", fetch_redirect_response=False)
        api.assert_called_with("/api/v1/teacher/worksheets/draft", "session", "POST", {
            "subject": "math", "title": "Работа над ошибками · Дроби", "max_attempts": 1, "expected_revision": 0,
            "items": [
                {"task_version_id": 150, "max_score": "1.00", "settings": {}},
                {"task_version_id": 152, "max_score": "3.00", "settings": {"hint": True}},
            ],
        })

    @patch("backend_client.get_json")
    def test_correction_rejects_foreign_attempt_before_writing(self, api):
        api.side_effect = [{"id": 2, "role": "teacher"}, BackendError(404, "Попытка не найдена")]
        response = self.client.post("/teacher/reviews/9/correction/", {"item": ["50"]})
        self.assertEqual(response.status_code, 404)
        self.assertEqual(api.call_count, 2)

    @patch("backend_client.get_json")
    def test_student_comments_link_only_published_feedback_to_the_original_position(self, api):
        data = {
            "/api/v1/me": {"id": 5, "role": "student"},
            "/api/v1/student/assignments?limit=11&before_id=50": [
                {"id": 8, "worksheet_id": 3, "student_id": 5, "worksheet_title": "Уравнения"},
            ],
            "/api/v1/assignments/8/attempts": [
                {"id": 11, "status": "reviewed", "attempt_no": 1, "submitted_at": "2026-11-29T09:00:00Z",
                 "result_published_at": "2026-11-29T11:00:00Z"},
                {"id": 12, "status": "submitted", "attempt_no": 2, "submitted_at": "2026-11-29T12:00:00Z"},
            ],
            "/api/v1/attempts/11/answers": [
                {"worksheet_item_id": 41, "position": 1, "result": {"comment": "Проверь знак < 0"}},
                {"worksheet_item_id": 42, "position": 2, "result": {"comment": ""}},
            ],
        }
        api.side_effect = lambda path, token: data[path]
        response = self.client.get("/student/comments/?from=2026-11-29&before_id=50")
        self.assertContains(response, "Проверь знак &lt; 0")
        self.assertContains(response, "/student/attempts/11/result/#answer-41")
        self.assertContains(response, '/student/comments/?from=2026-11-29')
        self.assertNotContains(response, "#answer-42")
        self.assertNotContains(response, "/student/attempts/12/result/")
        self.assertEqual(response["Cache-Control"], "no-store")
        api.assert_any_call("/api/v1/student/assignments?limit=11&before_id=50", "session")

    @patch("backend_client.get_json", side_effect=[{"id": 5, "role": "student"}, []])
    def test_empty_comments_offer_reset_only_if_dates_are_set(self, api):
        response = self.client.get("/student/comments/?from=2026-11-29")
        self.assertContains(response, "За этот период комментариев нет")
        self.assertContains(response, 'href="/student/comments/">посмотрите все комментарии')

    @patch("backend_client.get_json")
    def test_student_comments_reject_teacher_session(self, api):
        api.return_value = {"id": 2, "role": "teacher"}
        response = self.client.get("/student/comments/")
        self.assertEqual(response.status_code, 403)
        api.assert_called_once_with("/api/v1/me", "session")

    @patch("backend_client.get_json")
    def test_unknown_historical_deadlines_are_explained_without_inventing_a_rate(self, api):
        api.side_effect = [
            {"id": 5, "role": "student"},
            {"summary": {"count": 3, "score": "2.00", "maximum": "3.00", "percent": 67},
             "history": [], "recent": [], "by_student": [], "by_task_number": [], "next_cursor": "",
             "timed": 0, "on_time": 0, "timing_unknown": 3},
        ]
        response = self.client.get("/student/statistics/")
        self.assertContains(response, "Для 3 старых попыток")
        self.assertContains(response, "не включены в показатели своевременности")
        self.assertIsNone(response.context["on_time_rate"])

    @patch("statistics_ui.backend.get_json")
    def test_lower_overdue_rate_is_an_improvement_and_volume_uses_explicit_week_range(self, api):
        from statistics_ui import card_statistics
        from django.http import QueryDict
        summary = {"count": 4, "score": "5.00", "maximum": "10.00", "percent": 50}
        data = {"summary": summary, "history": [], "recent": [], "next_cursor": "", "timed": 4, "on_time": 3,
                "by_student": [], "by_task_number": [], "activity": []}
        api.side_effect = [data, {**data, "on_time": 2}, {"activity": []}]
        context = card_statistics(QueryDict("from=2026-12-01&to=2026-12-11&activity=week&month=2026-12&week=1"), "session", 4)
        late = next(item for item in context["cards"] if item["icon"] == "clock")
        self.assertEqual((late["tone"], late["meaning"], late["delta"]), ("good", "Просрочка снизилась", "-25 п.п."))
        self.assertEqual(context["activity"]["volume_period"], "01.12–07.12.2026")
        self.assertIn("month=2026-11&activity=week&week=5", context["activity"]["week_nav"]["back"])
        self.assertNotIn("Прогресс", [item["label"] for item in context["statistics_tabs"]])
