from unittest.mock import patch
from django.template.loader import render_to_string
from django.test import SimpleTestCase
from django.utils import timezone
from datetime import datetime
import re


class DecemberWorkflow(SimpleTestCase):
    def test_artwork_is_not_an_attachment(self):
        html = render_to_string(
            "task_condition.html",
            {
                "task": {
                    "condition_html": "<p>А<img src='/formula'>Б</p>",
                    "materials": [
                        {"inline": True, "name": "image_1.png", "url": "/formula"},
                        {"inline": False, "name": "table.ods", "url": "/table"},
                    ],
                }
            },
        )
        self.assertIn("Материалы к задаче", html)
        self.assertNotIn("image_1.png", html)
        self.assertEqual(html.count("/formula"), 1)
        self.assertEqual(html.count("/table"), 1)

    @patch("lesson_ui.backend.get_json")
    def test_filter_by_recipient(self, api):
        api.side_effect = [
            {"role": "teacher"},
            [
                dict(
                    id=i,
                    title=f"Урок {i}",
                    recipient_name=name,
                    student_id=i,
                    start_at="2026-12-10T12:00:00Z",
                    end_at="2026-12-10T13:00:00Z",
                )
                for i, name in [(12, "Аня"), (15, "Илья")]
            ],
        ]
        page = self.client.get("/teacher/lessons/?month=2026-12&recipient=student:12")
        self.assertContains(page, "Урок 12")
        self.assertNotContains(page, "Урок 15")

    @patch("lesson_ui.backend.get_json")
    def test_filter_includes_participating_group_lessons(self, api):
        api.side_effect = [
            {"role": "teacher"},
            [
                {
                    "id": 7,
                    "group_id": 51,
                    "recipient_name": "Группа",
                    "participants": [{"id": 12, "name": "Аня"}],
                    "title": "Алгебра в группе",
                    "start_at": "2026-12-10T12:00:00Z",
                    "end_at": "2026-12-10T13:00:00Z",
                }
            ],
        ]
        page = self.client.get("/teacher/lessons/?month=2026-12&recipient=student:12")
        self.assertContains(page, "Алгебра в группе")

    @patch("lesson_ui.backend.get_json")
    def test_result_links_by_role(self, api):
        activities = [
            dict(
                worksheet_id=n,
                attempt_id=n,
                title=f"Урок {n}",
                task_count=1,
                status=state,
            )
            for n, state in [(5, "draft"), (6, "submitted"), (7, "reviewed")]
        ]
        room = dict(
            title="Урок",
            individual=True,
            start_at="2026-12-11T12:00:00Z",
            end_at="2026-12-11T13:00:00Z",
            started_at="2026-12-11T12:00:00Z",
            activities=activities,
        )
        api.side_effect = [
            {"role": "student"},
            room,
            {"role": "teacher"},
            room,
            {"worksheets": []},
        ]
        student = self.client.get("/student/lessons/1/")
        self.assertContains(student, "/student/attempts/7/result/")
        self.assertNotContains(student, "/student/attempts/6/result/")
        teacher = self.client.get("/teacher/lessons/1/")
        self.assertContains(teacher, "Итоги", count=2)

    def test_device_zone_manual_override_and_invalid_zone(self):
        from timezone_ui import BrowserTimezone, timezone_context
        from django.test import RequestFactory

        factory = RequestFactory()
        for cookies, expected in [
            ({}, "UTC"),
            ({"edtech_device_tz": "America%2FLos_Angeles"}, "America/Los_Angeles"),
            (
                {
                    "edtech_device_tz": "America%2FLos_Angeles",
                    "edtech_tz": "Asia/Tokyo",
                },
                "Asia/Tokyo",
            ),
            ({"edtech_tz": "../../etc/passwd"}, "UTC"),
        ]:
            request = factory.get("/student/lessons/")
            request.COOKIES.update(cookies)
            self.assertEqual(
                BrowserTimezone(lambda q: timezone_context(q)["timezone_name"])(
                    request
                ),
                expected,
            )
        self.assertEqual(
            self.client.post("/settings/time-zone/", {"zone": "Asia/Tokyo"}).url,
            "/settings/?section=profile&saved=timezone",
        )
        self.assertEqual(
            self.client.post(
                "/settings/time-zone/", {"zone": "not/a/zone"}
            ).status_code,
            400,
        )

    @patch("reviews_ui.backend.get_json")
    def test_lesson_direct_result_waits_for_publication(self, api):
        api.side_effect = [
            {"role": "student"},
            {"id": 44, "assignment_id": 91, "status": "submitted"},
            {"lesson_id": 13, "feedback_mode": "immediate"},
        ]
        response = self.client.get("/student/attempts/44/result/")
        self.assertRedirects(
            response, "/student/lessons/13/", fetch_redirect_response=False
        )
        self.assertEqual(api.call_count, 3)
