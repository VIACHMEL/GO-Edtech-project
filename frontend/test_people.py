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
        self.assertNotContains(response, "private@example.test")
        self.assertEqual(response["Cache-Control"], "no-store")

    @patch("backend_client.get_json")
    def test_student_notes_forward_only_fields_in_active_form(self, api):
        api.side_effect = [self.profile, {"students": [self.student]}, {"note": "Повторить функции"}]
        response = self.client.post("/teacher/students/4/?tab=notes", {"action": "note", "note": "Повторить функции"})
        self.assertRedirects(response, "/teacher/students/4/?tab=notes&saved=1", fetch_redirect_response=False)
        api.assert_called_with("/api/v1/teacher/students/4/settings", "session", "PUT", {"note": "Повторить функции"})

    @patch("backend_client.get_json")
    def test_group_create_submits_members_in_the_same_request(self, api):
        api.side_effect = [self.profile, {"id": 3}]
        response = self.client.post("/teacher/groups/", {"action": "create", "name": "ЕГЭ · Математика",
                                    "subject": "Математика", "exam": "ege", "members": ["4", "7"]})
        self.assertRedirects(response, "/teacher/groups/3/", fetch_redirect_response=False)
        api.assert_called_with("/api/v1/teacher/groups", "session", "POST", {
            "name": "ЕГЭ · Математика", "subject": "Математика", "exam": "ege", "member_ids": [4, 7],
        })

    @patch("backend_client.get_json")
    def test_group_work_uses_all_recipients_instead_of_one_students_status(self, api):
        api.side_effect = [self.profile, {"groups": [self.group]}, {"total": 1, "rows": [{
            "id": 8, "worksheet_title": "Групповые графики", "distribution_id": "delivery",
            "recipients": [
                {"id": 8, "student_id": 4, "attempt_status": "reviewed", "due_at": "2030-12-20T15:00:00Z"},
                {"id": 9, "student_id": 5, "attempt_status": "draft", "due_at": None},
            ],
        }]}]
        response = self.client.get("/teacher/groups/3/?tab=assignments")
        self.assertContains(response, "Сдано 1 из 2")
        self.assertContains(response, "Разные сроки")
        self.assertContains(response, "/teacher/assignments/?tab=deliveries&amp;assignment=8")
        self.assertNotContains(response, "Опубликована")
