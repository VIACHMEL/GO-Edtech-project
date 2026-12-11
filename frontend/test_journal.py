from unittest.mock import patch

from django.core.files.uploadedfile import SimpleUploadedFile
from django.test import SimpleTestCase


class JournalTests(SimpleTestCase):
    def setUp(self):
        self.client.cookies["go_session"] = "session"
        self.row = {
            "id": 29, "title": "Дроби", "start_at": "2026-12-03T10:00:00Z",
            "end_at": "2026-12-03T11:00:00Z", "status": "completed", "payment": "paid",
            "revision": 2, "individual": True, "homework_id": 12, "homework_title": "Домашняя работа",
            "homework_status": "late", "materials": [{"id": 8, "name": "Урок.pptx", "shared": True}],
        }

    @patch("journal_ui.backend.get_json")
    def test_student_sees_lesson_and_material_with_no_payment_controls(self, api):
        api.side_effect = [{"id": 9, "role": "student"}, {"lessons": [self.row]}]
        response = self.client.get("/student/journal/")
        self.assertContains(response, "Дроби")
        self.assertContains(response, "Сдано с опозданием")
        self.assertContains(response, '/student/assignments/?assignment=12')
        self.assertContains(response, "/api/v1/journal/materials/8")
        self.assertNotContains(response, 'name="payment"')
        self.assertNotContains(response, "Оплачено")
        self.assertEqual(response["Cache-Control"], "no-store")

    @patch("journal_ui.backend.get_json")
    def test_teacher_passes_revision_and_homework_to_go(self, api):
        api.return_value = {"id": 3, "role": "teacher"}
        response = self.client.post("/teacher/journal/9/", {
            "action": "lesson", "lesson": 29, "revision": 2,
            "status": "completed", "payment": "paid", "homework": 12,
        })
        self.assertRedirects(response, "/teacher/journal/9/#lesson-29", fetch_redirect_response=False)
        api.assert_called_with("/api/v1/teacher/journal/9/lessons/29", "session", "PUT", {
            "expected_revision": 2, "status": "completed", "payment": "paid", "homework_id": 12,
        })

    @patch("journal_ui.backend.get_json")
    def test_student_cannot_enter_teacher_journal(self, api):
        api.return_value = {"id": 9, "role": "student"}
        self.assertEqual(self.client.get("/teacher/journal/9/").status_code, 403)
        api.assert_called_once_with("/api/v1/me", "session")

    @patch("journal_ui.backend.get_json")
    def test_journal_with_a_saved_cover_shows_only_lesson_content(self, api):
        api.side_effect = [
            {"id": 3, "role": "teacher"},
            {"student": {"id": 9, "name": "Анна", "has_cover": True}, "lessons": [self.row]},
        ]
        response = self.client.get("/teacher/students/9/?tab=journal")
        self.assertContains(response, "Дроби")
        self.assertContains(response, "План и ставка")
        self.assertTemplateUsed(response, "student_card_header.html")
        self.assertContains(response, 'aria-current="page">Журнал занятий')
        self.assertNotContains(response, "journal-cover")
        self.assertNotContains(response, "/api/v1/teacher/journal/9/cover")

    @patch("journal_ui.backend.get_json")
    def test_journal_tab_saves_fractional_hours_and_hourly_rate(self, api):
        api.return_value = {"id": 3, "role": "teacher"}
        response = self.client.post("/teacher/students/9/?tab=journal", {
            "action": "student", "revision": 0, "weekly_hours": "2,5", "rate": "1800.50",
        })
        self.assertRedirects(response, "/teacher/students/9/?tab=journal&saved=student", fetch_redirect_response=False)
        api.assert_called_with("/api/v1/teacher/journal/9", "session", "PUT", {
            "expected_revision": 0, "weekly_minutes": 150, "weekly_plan": "", "rate_kopecks": 180050,
        })

    @patch("journal_ui.backend.get_json")
    @patch("journal_ui.backend.request_json")
    def test_teacher_uploads_attachment_with_explicit_visibility(self, upload, api):
        api.return_value = {"id": 3, "role": "teacher"}
        response = self.client.post("/teacher/journal/9/", {
            "action": "upload", "lesson": 29, "shared": "on",
            "file": SimpleUploadedFile("урок.pptx", b"PPTX fixture"),
        })
        self.assertEqual(response.status_code, 302)
        upload.assert_called_once_with(
            "/api/v1/teacher/journal/9/lessons/29/materials?shared=1", "session", "POST",
            b"PPTX fixture", "application/octet-stream", extra_headers={"X-Journal-Filename": "%D1%83%D1%80%D0%BE%D0%BA.pptx"},
        )
