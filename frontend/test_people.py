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
        api.side_effect = [self.profile, {"students": [self.student], "total": 1}, {"groups": [self.group]}]
        response = self.client.get("/teacher/students/?student=4")
        self.assertContains(response, "Открыть карточку ученика")
        self.assertContains(response, 'href="/teacher/students/4/"')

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
        api.assert_called_with("/api/v1/results/summary?from=2026-12-01&student_id=4", "session")
