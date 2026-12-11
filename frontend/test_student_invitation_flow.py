from unittest.mock import patch

from django.test import Client, SimpleTestCase, override_settings
from django.urls import reverse

import backend_client as backend


@override_settings(ALLOWED_HOSTS=["testserver"])
class StudentInvitationFlowTests(SimpleTestCase):
    def setUp(self):
        self.url = reverse("teacher-invite")
        self.client.cookies["go_session"] = "mock-session"
        self.profile = {"name": "Преподаватель", "id": 8, "role": "teacher"}
        self.groups = {"groups": [{"id": 7, "name": "Математика"}]}

    @patch("backend_client.get_json")
    def test_account_creation_is_explicit_and_needs_only_a_name(self, api):
        api.return_value = self.profile
        response = self.client.get(self.url)
        self.assertContains(response, "Есть ли у ученика аккаунт?")
        self.assertContains(response, "Создать аккаунт")
        self.assertContains(response, "Дополнительные данные")
        self.assertEqual(api.call_count, 1)

    @patch("backend_client.get_json")
    def test_only_active_groups_are_offered_for_codes(self, api):
        api.side_effect = [self.profile, self.groups]
        response = self.client.get(self.url + "?mode=invite")
        api.assert_called_with(
            "/api/v1/teacher/groups?q=&status=active", "mock-session"
        )
        self.assertContains(response, "Математика")
        self.assertContains(response, "Без группы")
        self.assertContains(response, "Создать код")

    @patch("backend_client.get_json")
    def test_optional_group_and_email_are_forwarded_with_code_not_credentials(
        self, api
    ):
        api.side_effect = [self.profile, self.groups, {"token": "b" * 64}]
        response = self.client.post(
            self.url,
            {"action": "invite", "group_id": "7", "email": "demo@example.test"},
        )
        path, token, method, data = api.call_args.args
        self.assertEqual(
            (path, token, method),
            ("/api/v1/teacher/invitations", "mock-session", "POST"),
        )
        self.assertEqual(data["group_id"], 7)
        self.assertEqual(data["email"], "demo@example.test")
        self.assertContains(response, "Математика")
        self.assertContains(response, "Код приглашения готов")
        self.assertContains(response, "Скопировать код")
        self.assertEqual(response["Cache-Control"], "no-store")

    @patch("backend_client.get_json")
    def test_stale_group_is_not_silently_removed_from_invite(self, api):
        api.side_effect = [self.profile, {"groups": []}]
        response = self.client.post(
            self.url,
            {"action": "invite", "group_id": "9", "email": "demo@example.test"},
        )
        self.assertContains(response, "Группа недоступна", status_code=400)
        self.assertContains(response, "demo@example.test", status_code=400)
        self.assertEqual(api.call_count, 2)

    @patch("backend_client.get_json")
    def test_unavailable_group_list_does_not_block_individual_code(self, api):
        api.side_effect = [
            self.profile,
            backend.BackendError(503, "Unavailable"),
            {"token": "c" * 64},
        ]
        response = self.client.post(self.url, {"action": "invite"})
        self.assertNotIn("group_id", api.call_args.args[3])
        self.assertNotIn("email", api.call_args.args[3])
        self.assertContains(response, "Код приглашения готов")

    @patch("backend_client.get_json")
    def test_created_credentials_keep_private_cache_and_use_real_student_card(
        self, api
    ):
        api.side_effect = [
            self.profile,
            {"id": 11, "username": "testlogin", "password": "testpassword"},
        ]
        response = self.client.post(
            self.url, {"action": "credentials", "name": "Тестовый ученик"}
        )
        self.assertContains(response, "Аккаунт создан")
        self.assertContains(response, reverse("teacher-student-detail", args=[11]))
        self.assertContains(response, "Скопировать инструкцию для ученика")
        self.assertEqual(response["Cache-Control"], "no-store")
        self.assertEqual(
            api.call_args.args[:3],
            ("/api/v1/teacher/students/credentials", "mock-session", "POST"),
        )

    @patch("backend_client.get_json")
    def test_form_round_trip_on_conflict(self, api):
        api.side_effect = [self.profile, backend.BackendError(409, "Этот логин занят.")]
        response = self.client.post(
            self.url, {"action": "credentials", "name": "Тест", "username": "user123"}
        )
        self.assertContains(response, 'role="alert"', status_code=409)
        self.assertContains(response, 'value="user123"', status_code=409)
        self.assertContains(
            response, '<details class="invite-extra" open>', status_code=409
        )
        self.assertEqual(response["Cache-Control"], "no-store")

    @patch("backend_client.get_json")
    def test_csrf_required_to_create(self, api):
        self.assertEqual(
            Client(enforce_csrf_checks=True)
            .post(self.url, {"action": "credentials"})
            .status_code,
            403,
        )
        api.assert_not_called()
