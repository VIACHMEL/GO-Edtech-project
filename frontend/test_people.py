from unittest.mock import patch

from django.test import SimpleTestCase, override_settings
@override_settings(ALLOWED_HOSTS=["testserver"])
class TeacherPeopleTests(SimpleTestCase):
    def setUp(self):
        self.client.cookies["go_session"] = "session"
        self.profile = {"id": 1, "name": "Лев Орлов", "role": "teacher"}
        self.group = {"id": 3, "name": "ЕГЭ · Математика", "state": "active", "subject": "Математика", "member_count": 1}
        self.student = {"id": 4, "name": "Анна Крылова", "email": "private@example.test",
                        "username": "anna.kr", "telegram": "@anna_demo", "grade": 11,
                        "state": "active", "groups": [self.group]}

    @patch("backend_client.get_json")
    def test_roster_has_real_contact_columns_and_keeps_email_in_inspector(self, api):
        api.side_effect = [self.profile, {"students": [self.student], "total": 1}, {"groups": [self.group]}]
        response = self.client.get("/teacher/students/?group=3")
        for value in ("Анна Крылова", "anna.kr", "@anna_demo", "11 класс", "ЕГЭ · Математика"):
            self.assertContains(response, value)
        self.assertContains(response, 'href="?group=3" aria-current="page"')
        self.assertNotContains(response, 'href="/teacher/groups/"')
        self.assertNotContains(response, 'href="/teacher/workspace/"')
        self.assertNotContains(response, "private@example.test")
        self.assertEqual(response["Cache-Control"], "no-store")

    @patch("backend_client.get_json")
    def test_inspector_links_to_student_card(self, api):
        api.side_effect = [self.profile, {"students": [self.student], "total": 1}, {"groups": [self.group]}, [], {"rows": [], "total": 0}]
        response = self.client.get("/teacher/students/?student=4")
        self.assertContains(response, "Полный профиль")
        self.assertContains(response, 'href="/teacher/students/4/"')
        self.assertContains(response, 'Открепить ученика')

    @patch("backend_client.get_json")
    def test_unlink_requires_explicit_confirmation_for_this_student(self, api):
        for value in ("", "5"):
            api.side_effect = [self.profile, {"students": [self.student]}]
            result = self.client.post("/teacher/students/4/", {"action": "unlink", "confirm": value})
            self.assertEqual(result.status_code, 400)
        api.side_effect = [self.profile, {"students": [self.student]}, {"unlinked": True}]
        result = self.client.post("/teacher/students/4/", {"action": "unlink", "confirm": "4"})
        api.assert_called_with("/api/v1/teacher/students/4", "session", "DELETE")
        self.assertRedirects(result, "/teacher/students/?unlinked=1", fetch_redirect_response=False)

    @patch("backend_client.get_json")
    def test_student_notes_forward_only_fields_in_active_form(self, api):
        api.side_effect = [self.profile, {"students": [self.student]}, {"note": "Повторить функции"}]
        response = self.client.post("/teacher/students/4/?tab=notes", {"action": "note", "note": "Повторить функции"})
        self.assertRedirects(response, "/teacher/students/4/?tab=notes&saved=1", fetch_redirect_response=False)
        api.assert_called_with("/api/v1/teacher/students/4/settings", "session", "PUT", {"note": "Повторить функции"})

    @patch("backend_client.get_json")
    def test_statistics_is_scoped_to_the_open_student_card(self, api):
        api.side_effect = [
            self.profile, {"students": [self.student]},
            {"summary": {"count": 0, "score": "0", "maximum": "0", "percent": None},
             "history": [], "recent": [], "by_student": [], "by_task_number": [], "next_cursor": "older"},
        ]
        response = self.client.get("/teacher/students/4/?tab=statistics&stat_view=works&student=19&from=2026-12-01")
        self.assertTemplateUsed(response, "student_card_header.html")
        self.assertContains(response, 'href="?tab=statistics" aria-current="page">Статистика')
        self.assertNotContains(response, "Прогресс")
        self.assertContains(response, "?from=2026-12-01&amp;tab=statistics&amp;stat_view=works&amp;cursor=older")
        api.assert_called_with("/api/v1/results/summary?from=2026-12-01&student_id=4&tz=UTC", "session")

    @patch("backend_client.get_json")
    def test_edit_link_renders_real_input_and_post_saves_only_contact_fields(self, api):
        students = {"students": [self.student]}
        api.side_effect = [self.profile, students, {"phone": "+1234"}]
        edit = self.client.get("/teacher/students/4/?tab=overview&edit=1")
        self.assertContains(edit, 'name="phone" autofocus')
        self.assertContains(edit, 'value="+1234"')
        self.assertContains(edit, 'href="?tab=overview">Отмена')
        api.side_effect = [self.profile, students, {}]
        result = self.client.post("/teacher/students/4/?tab=overview&edit=1",
                                  {"action": "contacts", "phone": "+99", "note": "не менять"})
        self.assertRedirects(result, "/teacher/students/4/?tab=overview&saved=1", fetch_redirect_response=False)
        api.assert_called_with("/api/v1/teacher/students/4/settings", "session", "PUT",
                               {"phone": "+99", "telegram": "", "program": "", "avatar_color": ""})

    @patch("backend_client.get_json")
    def test_page_range_matches_visible_rows_and_removes_empty_contact_column(self, api):
        students = [{**self.student, "id": n, "username": "", "telegram": ""} for n in range(1, 29)]
        api.side_effect = [self.profile, {"students": students, "total": 28}, {"groups": []}]
        page = self.client.get("/teacher/students/?size=25&page=2")
        self.assertContains(page, "Ученики 26–28 из 28")
        self.assertNotContains(page, "Логин / Telegram")
        self.assertEqual(len(page.context["students"]), 3)

    @patch("backend_client.get_json")
    def test_completed_work_distinguishes_zero_result_and_real_submission_from_deadline(self, api):
        row = {"id": 5, "attempt_id": 8, "due_at": "2026-01-30T00:00:00Z", "status": "active",
               "attempt_status": "reviewed", "submitted_at": "2026-01-02T10:00:00Z", "worksheet_title": "Дроби",
               "result_published_at": "2026-01-03T10:00:00Z", "score":"0", "max_score":"10"}
        api.side_effect = [self.profile, {"students": [self.student]}, {"rows": [row], "total": 1}]
        page = self.client.get("/teacher/students/4/?tab=homework&work_status=completed")
        self.assertContains(page, "Фактическая сдача"); self.assertContains(page, "02.01.2026")
        self.assertContains(page, "0 / 10"); self.assertNotContains(page, "30.01.2026")

    @patch("backend_client.get_json")
    def test_materials_pagination_and_visibility_labels(self, api):
        api.side_effect = [self.profile, {"students": [self.student]}, [], {"next_cursor":12, "lessons":[
            {"id":1, "start_at":"2026-12-01T10:00:00Z", "title":"Дроби",
             "materials":[{"id":7,"name":"пример.pdf","shared":True}]}]}]
        page = self.client.get("/teacher/students/4/?tab=boards")
        api.assert_called_with("/api/v1/teacher/journal/4?materials=1", "session")
        self.assertContains(page, "/api/v1/journal/materials/7")
        self.assertContains(page, "Доступен ученику")
        self.assertContains(page, "tab=boards&amp;cursor=12")
