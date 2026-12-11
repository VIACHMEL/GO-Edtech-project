from unittest.mock import patch

from django.core.files.uploadedfile import SimpleUploadedFile
from django.test import Client, SimpleTestCase, override_settings

from backend_client import BackendError, post_workspace_file


PROFILE = {"id": 1, "role": "teacher", "name": "Репетитор"}
API = "/api/v1/teacher/workspace/items"
TABLE = {
    "id": 7, "kind": "table", "title": "Дроби", "revision": 2,
    "content": {"rows": [["Тема", "Статус"], ["Дроби", "Повторить"]]},
}


@override_settings(ALLOWED_HOSTS=["testserver"])
class WorkspaceTests(SimpleTestCase):
    def setUp(self):
        self.client.cookies["go_session"] = "session"

    @patch("backend_client.get_json", side_effect=[PROFILE, []])
    def test_empty_library_keeps_each_creation_action_available(self, api):
        response = self.client.get("/teacher/workspace/")
        self.assertContains(response, "Библиотека пока пуста")
        for kind in ("note", "document", "table", "file"):
            self.assertContains(response, f'href="/teacher/workspace/?new={kind}"', count=1)
        api.assert_any_call(API + "?limit=21", "session")

    @patch("backend_client.get_json", side_effect=[PROFILE, TABLE])
    def test_open_material_from_go(self, api):
        response = self.client.get("/teacher/workspace/7/")
        self.assertContains(response, "Повторить")
        self.assertContains(response, 'href="/teacher/workspace/7/?edit=1"')
        self.assertEqual(response.headers["Cache-Control"], "no-store")
        api.assert_any_call(API + "/7", "session")

    @patch("backend_client.get_json", side_effect=[PROFILE, {"id": 7}])
    def test_save_plain_text_note(self, api):
        response = self.client.post("/teacher/workspace/?new=note", {"title": "Урок", "text": "A\nB"})
        self.assertRedirects(response, "/teacher/workspace/7/", fetch_redirect_response=False)
        api.assert_called_with(API, "session", "POST", {
            "kind": "note", "title": "Урок", "content": {"text": "A\nB"},
        })

    @patch("backend_client.get_json", side_effect=[PROFILE, TABLE, BackendError(409, "Материал уже изменился.")])
    def test_conflict_keeps_unsaved_table_and_stale_revision(self, api):
        response = self.client.post("/teacher/workspace/7/?edit=1", {
            "title": "Дроби", "expected_revision": "1", "columns": "2", "cell": ["Тема", "Локальная правка"],
        })
        self.assertContains(response, "Материал уже изменился.", status_code=409)
        self.assertContains(response, 'value="Локальная правка"', status_code=409)
        self.assertContains(response, 'name="expected_revision" value="1"', status_code=409)
        api.assert_any_call(API + "/7", "session", "PUT", {
            "kind": "table", "title": "Дроби", "expected_revision": 1,
            "content": {"rows": [["Тема", "Локальная правка"]]},
        })

    @patch("backend_client.get_json", return_value={"id": 2, "role": "student"})
    def test_student_cannot_open_workspace(self, api):
        self.assertEqual(self.client.get("/teacher/workspace/7/").status_code, 403)
        api.assert_called_once_with("/api/v1/me", "session")

    @patch("backend_client.get_json", side_effect=[PROFILE, BackendError(404, "Запись не найдена")])
    def test_foreign_item_remains_unavailable(self, api):
        response = self.client.get("/teacher/workspace/7/")
        self.assertEqual(response.status_code, 404)
        self.assertEqual(response.headers["Cache-Control"], "no-store")
        api.assert_called_with(API + "/7", "session")

    @patch("backend_client.post_workspace_file", return_value={"id": 7})
    @patch("backend_client.get_json", return_value=PROFILE)
    def test_upload_with_token_and_download_with_attachment(self, api, upload):
        file = SimpleUploadedFile("дроби.pdf", b"%PDF-1.7\n%%EOF\n", content_type="application/pdf")
        response = self.client.post("/teacher/workspace/?new=file", {"title": "Дроби", "file": file})
        self.assertRedirects(response, "/teacher/workspace/7/", fetch_redirect_response=False)
        upload.assert_called_once_with("session", "Дроби", "дроби.pdf", b"%PDF-1.7\n%%EOF\n")
        with patch("backend_client.get_workspace_file", return_value=(b"bytes", "application/pdf", "дроби.pdf")) as download:
            response = self.client.get("/teacher/workspace/7/download/")
            self.assertEqual(response.status_code, 200)
            self.assertEqual(b"".join(response.streaming_content), b"bytes")
            self.assertEqual(response.headers["Cache-Control"], "no-store")
            self.assertTrue(response.headers["Content-Disposition"].startswith("attachment; filename*=utf-8''"))
            download.assert_called_once_with(7, "session")

    @patch("backend_client.get_json")
    def test_workspace_forms_require_csrf(self, api):
        client = Client(enforce_csrf_checks=True)
        response = client.post("/teacher/workspace/?new=note", {"title": "Без CSRF", "text": ""})
        self.assertEqual(response.status_code, 403)
        api.assert_not_called()

    @patch("backend_client.request_json", return_value={"id": 4})
    def test_upload_client_encodes_filename_without_header_injection(self, request):
        content = b"%PDF-1.7\n%%EOF\n"
        self.assertEqual(post_workspace_file("session", "Дроби", "дроби\nX-Evil: yes.pdf", content), {"id": 4})
        path, token, method, body, content_type = request.call_args.args
        self.assertEqual((path, token, method), (API + "/upload", "session", "POST"))
        self.assertTrue(content_type.startswith("multipart/form-data; boundary="))
        self.assertIn(b"%0AX-Evil%3A%20yes.pdf", body)
        self.assertNotIn(b"\nX-Evil:", body)
        self.assertIn(content, body)
