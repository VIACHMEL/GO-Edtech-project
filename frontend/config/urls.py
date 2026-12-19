from timezone_ui import choose_zone
from account_ui import account_settings, avatar_image, password_request, password_reset
from admin_ui import admin_account_action, admin_account_password, admin_cabinet, admin_login, admin_logout
from people_ui import teacher_group_detail, teacher_groups, teacher_invite, teacher_student_detail, teacher_students
from django.urls import path
from django.views.generic import TemplateView

from pages import login, logout, account
from telegram_login_ui import telegram_login

from calendar_ui import calendar_page
from crm_ui import teacher_crm
from google_calendar_ui import google_calendar_callback, google_calendar_page
from lesson_ui import lesson_answers, lesson_list, lesson_room
from knowledge_ui import knowledge
from pages import index, register, teacher_builder, not_connected, solve
from learning_ui import (
    accept_invitation, assign_worksheet, manage_assignment,
    save_answer, save_worksheet, start_attempt, student_assignments, submit_attempt, teacher_assignment_progress,
    teacher_assignments, upload_answer_photo,
)
from reviews_ui import attempt_photo, create_correction, publish_result, review_answer, review_selection, student_result, teacher_review, teacher_reviews
from statistics_ui import result_history
from task_bank import pick_bank_tasks, teacher_bank, teacher_generate, teacher_worksheet_action, teacher_worksheets
from journal_ui import journal
from workspace_ui import teacher_workspace, teacher_workspace_download


urlpatterns = [
    path("settings/time-zone/",choose_zone,name="choose-timezone"),
    path("admin/login/", admin_login, name="admin-login"),
    path("admin/logout/", admin_logout, name="admin-logout"),
    path("admin/", admin_cabinet, name="admin-overview"),
    path("admin/users/", admin_cabinet, {"section": "users"}, name="admin-users"),
    path("admin/users/<int:user_id>/", admin_cabinet, {"section": "users"}, name="admin-user"),
    path("admin/users/<int:user_id>/actions/", admin_account_action, name="admin-account-action"),
    path("admin/users/<int:user_id>/password/", admin_account_password, name="admin-account-password"),
    path("admin/imports/", admin_cabinet, {"section": "imports"}, name="admin-imports"),
    path("login/", login),
    path("login/telegram/", telegram_login, name="telegram-login"),
    path("login/help/", password_request, name="login-help"),
    path("reset-password/", password_reset, name="reset-password"),
    path("avatars/<int:owner>/", avatar_image, name="avatar-image"),
    path("settings/", account_settings, name="account-settings"),
    path("logout/", logout),
    path("", index),
    path("privacy/", TemplateView.as_view(template_name="privacy.html"), name="privacy"),
    path("terms/", TemplateView.as_view(template_name="terms.html"), name="terms"),
    path("register/", register),
    path("teacher/", account),
    path("teacher/students/", teacher_students, name="teacher-students"),
    path("teacher/students/<int:student_id>/", teacher_student_detail, name="teacher-student-detail"),
    path("teacher/students/invite/", teacher_invite, name="teacher-invite"),
    path("teacher/groups/", teacher_groups, name="teacher-groups"),
    path("teacher/groups/<int:group_id>/", teacher_group_detail, name="teacher-group-detail"),
    path("teacher/workspace/", teacher_workspace, name="teacher-workspace"),
    path("teacher/knowledge/", knowledge, {"role": "teacher"}, name="teacher-knowledge"),
    path("teacher/knowledge/new/", knowledge, {"role": "teacher", "adding": True}, name="knowledge-new"),
    path("teacher/knowledge/<int:video_id>/", knowledge, {"role": "teacher"}, name="knowledge-edit"),
    path("teacher/workspace/<int:item_id>/", teacher_workspace, name="teacher-workspace-item"),
    path("teacher/workspace/<int:item_id>/download/", teacher_workspace_download, name="teacher-workspace-download"),
    path("teacher/reviews/", teacher_reviews, name="teacher-reviews"),
    path("teacher/reviews/<int:attempt>/", teacher_review, name="teacher-review"),
    path("teacher/reviews/<int:attempt>/answers/<int:item>/", review_answer, name="teacher-review-answer"),
    path("teacher/reviews/<int:attempt>/selection/", review_selection, name="teacher-review-selection"),
    path("teacher/reviews/<int:attempt>/publish/", publish_result, name="teacher-publish-result"),
    path("teacher/reviews/<int:attempt>/correction/", create_correction, name="teacher-create-correction"),
    path("teacher/statistics/", result_history, {"role": "teacher"}, name="teacher-statistics"),
    path("teacher/bank/", teacher_bank, name="teacher-bank"),
    path("teacher/bank/generate/", teacher_generate, name="teacher-generate"),
    path("teacher/bank/pick/", pick_bank_tasks, name="teacher-pick-tasks"),
    path("teacher/worksheets/", teacher_worksheets, name="teacher-worksheets"),
    path("teacher/worksheets/<int:worksheet_id>/<str:action>/", teacher_worksheet_action, name="teacher-worksheet-action"),
    path("teacher/builder/", teacher_builder),
    path("teacher/builder/save/", save_worksheet),
    path("teacher/calendar/", calendar_page, {"role": "teacher"}),
    path("teacher/calendar/google/", google_calendar_page, name="google-calendar"),
    path("teacher/calendar/google/callback/", google_calendar_callback, name="google-calendar-callback"),
    path("teacher/lessons/", lesson_list, {"role": "teacher"}, name="teacher-lessons"),
    path("teacher/lessons/<int:lesson>/", lesson_room, {"role": "teacher"}, name="teacher-lesson-room"),
    path("teacher/lessons/<int:lesson>/attempts/<int:attempt>/answers/", lesson_answers, name="teacher-lesson-answers"),
    path("teacher/crm/", teacher_crm, name="teacher-crm"),
    path("student/", account),
    path("student/calendar/", calendar_page, {"role": "student"}),
    path("student/lessons/", lesson_list, {"role": "student"}, name="student-lessons"),
    path("student/lessons/<int:lesson>/", lesson_room, {"role": "student"}, name="student-lesson-room"),
    path("student/assignments/", student_assignments),
    path("student/invitations/accept/", accept_invitation, name="student-accept-invitation"),
    path("student/comments/", result_history, {"role": "student", "comments_only": True}, name="student-comments"),
    path("student/statistics/", result_history, {"role": "student"}, name="student-statistics"),
    path("student/knowledge/", knowledge, {"role": "student"}, name="student-knowledge"),
    path("solve/", solve),
    path("teacher/assignments/", teacher_assignments, name="teacher-assignments"),
    path("teacher/assignments/issue/", assign_worksheet),
    path("teacher/assignments/<int:assignment>/manage/", manage_assignment, name="teacher-manage-assignment"),
    path("teacher/assignments/<int:assignment>/progress/", teacher_assignment_progress, name="teacher-assignment-progress"),
    path("student/assignments/<int:assignment>/start/", start_attempt),
    path("student/attempts/<int:attempt>/result/", student_result, name="student-result"),
    path("attempts/<int:attempt>/answers/<int:item>/photos/<str:filename>/", attempt_photo, name="attempt-photo"),
    path("solve/attempt/<int:attempt>/answer/<int:item>/", save_answer),
    path("solve/attempt/<int:attempt>/answer/<int:item>/photo/", upload_answer_photo),
    path("solve/attempt/<int:attempt>/submit/", submit_attempt),
    path("teacher/journal/", journal, {"role": "teacher"}, name="teacher-journal"),
    path("teacher/journal/<int:student>/", journal, {"role": "teacher"}, name="teacher-journal-student"),
    path("student/journal/", journal, {"role": "student"}, name="student-journal"),
]
