from unittest.mock import patch

from django.test import SimpleTestCase, override_settings


@override_settings(ALLOWED_HOSTS=["testserver"])
class TeacherGroupTests(SimpleTestCase):
    @patch("backend_client.get_json", side_effect=[{"role": "teacher"}, {"id": 3}])
    def test_create_group_with_existing_roster_members(self, api):
        self.client.cookies["go_session"] = "session"
        response = self.client.post("/teacher/groups/?new=1", {
            "action": "create", "name": "QA group", "subject": "math", "exam": "oge", "members": ["7"],
        })
        self.assertRedirects(response, "/teacher/groups/3/", fetch_redirect_response=False)
        api.assert_called_with("/api/v1/teacher/groups", "session", "POST", {
            "name": "QA group", "subject": "math", "exam": "oge", "member_ids": [7],
        })
