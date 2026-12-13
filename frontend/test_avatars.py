from unittest.mock import patch

from django.core.files.uploadedfile import SimpleUploadedFile
from django.test import SimpleTestCase, override_settings


@override_settings(ALLOWED_HOSTS=["testserver"])
class AvatarTests(SimpleTestCase):
    @patch("account_ui.backend.get_json")
    def test_preset_and_reset(self, api):
        self.client.cookies["go_session"] = "mine"
        for role in ("teacher", "student"):
            api.return_value = {"id": 5, "role": role, "name": "Саша", "avatar": 4}
            self.assertContains(self.client.get("/settings/"), 'name="preset"', count=10)
            for fields, value in [({"preset": "10"}, 10), ({"preset": "4", "reset_avatar": "yes"}, 0)]:
                response = self.client.post("/settings/", {"action": "avatar", **fields})
                self.assertEqual(response.status_code, 302)
                api.assert_called_with("/api/v1/me/avatar", "mine", "PUT", {"preset": value})

    @patch("account_ui.backend.post_private_photo")
    @patch("account_ui.backend.get_json", return_value={"id": 5, "role": "student", "name": "Саша"})
    def test_reject_oversized_upload(self, api, upload):
        response = self.client.post("/settings/", {
            "action": "avatar", "photo": SimpleUploadedFile("photo.jpg", b"x" * (5 * 1024 * 1024 + 1))
        })
        self.assertContains(response, "Выберите фото", status_code=413)
        upload.assert_not_called()
