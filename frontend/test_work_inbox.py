from datetime import datetime, timezone
from unittest.mock import patch
from django.test import SimpleTestCase, override_settings
from work_lists import profile_agenda_groups, queue_batches


@override_settings(ALLOWED_HOSTS=["testserver"])
class WorkInboxTests(SimpleTestCase):
    def test_queue_does_not_merge_variants_with_same_title(self):
        rows = [{"worksheet_title": "Логика", "worksheet_id": n, "student_id": i} for i,n in enumerate([8,2,8])]
        groups = queue_batches(rows)
        self.assertEqual([[r["student_id"] for r in group["rows"]] for group in groups], [[0,2],[1]])

    def test_active_profile_separates_late_from_submitted_and_orders_deadlines(self):
        def row(n, **details):
            return {"id":n,"status":"active","local_deadline":datetime(2026,12,n,10,tzinfo=timezone.utc),**details}
        rows=[row(19),row(7,deadline_passed=True),row(14),row(2,deadline_passed=True,attempt_status="submitted"),
              row(3,local_deadline=None)]
        groups=profile_agenda_groups(rows)
        self.assertEqual([(g["key"], [r["id"] for r in g["rows"]]) for g in groups],
                         [("late",[7]),("submitted",[2]),("scheduled",[14,19]),("undated",[3])])

    @patch("backend_client.get_json")
    def test_queue_first_review_uses_current_student_scope_and_local_date(self,api):
        self.client.cookies["go_session"]="x"; self.client.cookies["edtech_tz"]="Europe/Moscow"
        api.side_effect=[{"role":"teacher"},{"rows":[{"worksheet_id":3,"worksheet_title":"Логика","student_id":5,
                        "id":9,"attempt_id":12,"submitted_at":"2026-12-10T22:00:00Z"}],"total":1},
                        {"students":[{"id":5,"name":"Анна"}]}]
        response=self.client.get("/teacher/reviews/?student=5&tab=review")
        self.assertContains(response,'Начать проверку')
        self.assertContains(response,'11 декабря 2026')
        self.assertContains(response,'01:00')
        self.assertContains(response, '?tab=review&amp;student=5')
        self.assertContains(response, 'История попыток')
