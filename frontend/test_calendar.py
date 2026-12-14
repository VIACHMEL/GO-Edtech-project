from unittest.mock import patch

from django.test import Client, SimpleTestCase

import backend_client


TEACHER = {"id": 2, "role": "teacher", "name": "Ирина"}
STUDENT = {"id": 5, "role": "student", "name": "Лев"}
TEACHER_LESSONS = "/api/v1/teacher/lessons"
WEEK_QUERY = "?from=2026-11-30&to=2026-12-07"
LESSON = {
    "id": 12, "title": "Разбор пробника", "revision": 3,
    "start_at": "2026-11-29T22:15:00Z", "end_at": "2026-11-29T23:00:00Z",
    "group_id": 7, "recipient_name": "Группа ЕГЭ",
}


class CalendarLessonTests(SimpleTestCase):
    def setUp(self):
        self.client.cookies["edtech_tz"]="Europe/Moscow"
        self.client.cookies["go_session"] = "session"

    @patch("backend_client.get_json", side_effect=[STUDENT, [], [LESSON | {"teacher_name": "Ирина"}]])
    def test_month_grid_shows_selected_day_agenda_and_week_link(self, api):
        response = self.client.get("/student/calendar/?view=month&day=2026-11-30")
        self.assertContains(response, "Ноябрь 2026")
        self.assertContains(response, "Разбор пробника")
        self.assertContains(response, 'href="/student/lessons/12/"')
        self.assertContains(response, 'href="/student/calendar/?week=2026-11-30"')
        api.assert_called_with("/api/v1/student/lessons?from=2026-11-01&to=2026-12-01", "session")

    @patch("backend_client.get_json")
    def test_student_sees_schedule_and_deadlines_together(self, api):
        api.side_effect = [
            STUDENT,
            [{"id": 8, "status": "active", "due_at": "2026-11-30T06:00:00Z",
              "worksheet_title": "Домашняя работа"}],
            [{key: LESSON[key] for key in ("id", "title", "start_at", "end_at")}
             | {"teacher_name": "Ирина"}],
        ]
        response = self.client.get("/student/calendar/?week=2026-12-01")
        self.assertContains(response, "Разбор пробника")
        self.assertContains(response, "01:15")
        self.assertContains(response, "Ирина")
        self.assertContains(response, "/student/assignments/?assignment=8")
        self.assertNotContains(response, "Запланировать занятие")
        self.assertNotContains(response, "edit=12")
        self.assertEqual(response["Cache-Control"], "no-store")
        api.assert_called_with("/api/v1/student/lessons" + WEEK_QUERY, "session")

    @patch("backend_client.get_json")
    def test_teacher_opens_edit_form_with_moscow_time(self, api):
        api.side_effect = [
            TEACHER, LESSON, {"students": []},
            {"groups": [{"id": 7, "name": "Группа ЕГЭ", "member_count": 2}]},
            [], [LESSON],
        ]
        response = self.client.get("/teacher/calendar/?week=2026-11-30&edit=12")
        self.assertContains(response, "Изменить занятие")
        self.assertContains(response, 'value="2026-11-30T01:15"')
        self.assertContains(response, 'value="group:7" selected')
        self.assertContains(response, 'value="3"')
        self.assertContains(response, "Группа ЕГЭ")

    @patch("backend_client.get_json")
    def test_teacher_can_keep_archived_group_as_original_recipient(self, api):
        api.side_effect = [TEACHER, LESSON, {"students": []}, {"groups": []}, [], [LESSON]]
        response = self.client.get("/teacher/calendar/?week=2026-11-30&edit=12")
        self.assertContains(response, '<option value="group:7" selected>Группа ЕГЭ · прежний получатель</option>')

        api.side_effect = [TEACHER, LESSON, {"students": []}, {"groups": []},
                           LESSON | {"start_at": "2026-12-07T15:00:00Z"}]
        response = self.client.post("/teacher/calendar/?week=2026-11-30", {
            "lesson_id": 12, "title": "Разбор пробника", "recipient": "group:7",
            "expected_revision": 3, "start_at": "2026-12-07T18:00", "end_at": "2026-12-07T19:00",
        })
        self.assertRedirects(response, "/teacher/calendar/?week=2026-12-07#lesson-12",
                             fetch_redirect_response=False)
        api.assert_called_with(TEACHER_LESSONS + "/12", "session", "PUT", {
            "title": "Разбор пробника", "group_id": 7, "expected_revision": 3,
            "start_at": "2026-12-07T18:00:00+03:00", "end_at": "2026-12-07T19:00:00+03:00",
        })

    @patch("backend_client.get_json")
    def test_teacher_edit_keeps_unlinked_student_as_original_recipient(self, api):
        individual = {key: value for key, value in LESSON.items() if key != "group_id"}
        individual.update(student_id=5, recipient_name="Лев")
        api.side_effect = [TEACHER, individual, {"students": []}, {"groups": []}, [], [individual]]
        response = self.client.get("/teacher/calendar/?week=2026-11-30&edit=12")
        self.assertContains(response, '<option value="student:5" selected>Лев · прежний получатель</option>')

    @patch("backend_client.get_json")
    def test_teacher_saves_lesson_in_moscow_and_opens_new_week(self, api):
        api.side_effect = [
            TEACHER, {"students": [{"id": 5, "name": "Лев"}]}, {"groups": []},
            {"id": 13, "start_at": "2026-12-07T15:00:00Z"},
        ]
        response = self.client.post("/teacher/calendar/?week=2026-11-30&new=1", {
            "title": "Занятие", "recipient": "student:5",
            "start_at": "2026-12-07T18:00", "end_at": "2026-12-07T19:00",
        })
        api.assert_called_with(TEACHER_LESSONS, "session", "POST", {
            "title": "Занятие", "student_id": 5,
            "start_at": "2026-12-07T18:00:00+03:00", "end_at": "2026-12-07T19:00:00+03:00",
        })
        self.assertRedirects(response, "/teacher/calendar/?week=2026-12-07#lesson-13",
                             fetch_redirect_response=False)

    @patch("backend_client.get_json")
    def test_conflict_retains_entered_values_and_offers_latest_version(self, api):
        current = LESSON | {"group_id": 8, "recipient_name": "Новая группа"}
        api.side_effect = [
            TEACHER, current, {"students": []}, {"groups": []},
            backend_client.BackendError(409, "Занятие уже изменено."), [], [current],
        ]
        response = self.client.post("/teacher/calendar/?week=2026-11-30", {
            "title": "Новое название", "recipient": "group:7", "expected_revision": 2,
            "lesson_id": 12,
            "start_at": "2026-12-02T18:00", "end_at": "2026-12-02T19:00",
        })
        self.assertContains(response, "Занятие уже изменено.", status_code=409)
        self.assertContains(response, 'value="Новое название"', status_code=409)
        self.assertContains(response, "Открыть актуальную версию", status_code=409)
        self.assertContains(response, 'href="/teacher/calendar/?week=2026-11-30&amp;edit=12#lesson-form"', status_code=409)
        api.assert_any_call(TEACHER_LESSONS + "/12", "session", "PUT", {
            "title": "Новое название", "group_id": 7, "expected_revision": 2,
            "start_at": "2026-12-02T18:00:00+03:00", "end_at": "2026-12-02T19:00:00+03:00",
        })

    @patch("backend_client.get_json")
    def test_student_cannot_write_or_access_teacher_form(self, api):
        api.return_value = STUDENT
        response = self.client.post("/teacher/calendar/?new=1", {"title": "Занятие"})
        self.assertEqual(response.status_code, 403)
        api.assert_called_once_with("/api/v1/me", "session")
        response = self.client.post("/student/calendar/", {"title": "Занятие"})
        self.assertEqual(response.status_code, 405)

    @patch("backend_client.get_json")
    def test_calendar_requires_csrf_for_writes(self, api):
        client = Client(enforce_csrf_checks=True)
        client.cookies["go_session"] = "session"
        response = client.post("/teacher/calendar/?new=1", {"title": "Занятие"})
        self.assertEqual(response.status_code, 403)
        api.assert_not_called()

    @patch("backend_client.get_json")
    def test_calendar_filter_counts_and_conflicts_are_distinct_from_deadlines(self, api):
        dates = {"start_at": "2026-12-01T10:00:00Z", "end_at": "2026-12-01T11:00:00Z"}
        lesson = {**LESSON, **dates}
        overlapping = {**lesson, "id": 13, "start_at": "2026-12-01T10:30:00Z", "end_at": "2026-12-01T11:30:00Z"}
        adjacent = {**lesson, "id": 14, "start_at": "2026-12-01T11:30:00Z", "end_at": "2026-12-01T12:15:00Z"}
        deadline = {"id": 8, "status": "active", "due_at": dates["start_at"], "worksheet_title":"Домашняя работа"}
        for kind,count in [("",4),("deadline",1),("lesson",3)]:
            api.side_effect = [STUDENT, [deadline], [lesson, overlapping, adjacent]]
            res=self.client.get("/student/calendar/",{"view":"month","day":"2026-12-01","kind":kind})
            self.assertEqual(len(res.context["agenda"]),count)
            if kind!="deadline":
                self.assertEqual([x.get("overlap", False) for x in res.context["agenda"] if "end" in x], [True,True,False])
            self.assertEqual(next(d["lesson_count"] for d in res.context["days"] if d["selected"]),3 if kind!="deadline" else 0)

    @patch("backend_client.get_json")
    def test_availability_returns_authorized_local_wall_times_only(self, api):
        api.side_effect=[TEACHER,[LESSON]]
        res=self.client.get("/teacher/calendar/?availability=2026-11-30&until=2026-11-30")
        self.assertEqual(res["Cache-Control"],"no-store")
        self.assertEqual(res.json()["busy"],[{"id":12,"title":"Разбор пробника","start":"2026-11-30T01:15","end":"2026-11-30T02:00"}])

    @patch("backend_client.get_json")
    def test_planner_queries_go_in_local_timezone_and_never_falls_back_on_failure(self, api):
        path = "/teacher/calendar/?availability=2026-12-14&until=2026-12-14&slots=1&open=16:00&close=20:00&gap=10&minutes=60"
        api.side_effect = [TEACHER, {"google": True, "slots": []}]
        response = self.client.get(path)
        self.assertEqual(response.json(), {"google": True, "slots": []})
        self.assertIn("/google-calendar/slots?", api.call_args.args[0])
        self.assertIn("to=2026-12-15&timezone=Europe%2FMoscow", api.call_args.args[0])
        api.side_effect = [TEACHER, backend_client.BackendError(503, "internal")]
        response = self.client.get(path)
        self.assertEqual(response.status_code, 503)
        self.assertNotIn("slots", response.json())
        self.assertNotContains(response, "internal", status_code=503)

    @patch("backend_client.get_json")
    def test_google_window_builds_form_with_exact_wall_time_and_length(self, api):
        api.side_effect = [TEACHER,{"students":[{"id":5,"name":"Лев"}]},{"groups":[]},[],[]]
        r=self.client.get("/teacher/calendar/?view=month&day=2030-12-04&new=1&slot=09%3A15&minutes=35")
        self.assertContains(r,'value="2030-12-04T09:15"')
        self.assertContains(r,'value="2030-12-04T09:50"')
