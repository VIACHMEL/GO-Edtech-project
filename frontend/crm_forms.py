"""Поле формы отображает рубли, а API принимает целые копейки."""
from decimal import Decimal, ROUND_HALF_UP

from django import forms


STATUSES = [
    ("active", "Активен"), ("paused", "На паузе"),
    ("completed", "Завершил занятия"), ("prospect", "Пробный период"),
]
BILLING = [("hourly", "За каждое занятие"), ("package", "Пакет по предоплате")]
LESSON_STATUSES = [
    ("planned", "Запланировано"), ("held", "Проведено"),
    ("canceled", "Отменено"), ("no_show", "Ученик не пришёл"),
]
KINDS = {"lesson": "Занятие", "payment": "Оплата", "expense": "Расход"}
EXPENSE_CATEGORIES = ("Сервисы", "Реклама")
RETIRED_EXPENSE_CATEGORIES = frozenset({"транспорт", "материалы"})
DATE_WIDGET = forms.DateInput(attrs={"type": "date"}, format="%Y-%m-%d")


def rubles_field(label, minimum=0, required=True):
    return forms.DecimalField(
        label=label, min_value=Decimal(minimum), max_value=Decimal("100000000.00"),
        max_digits=11, decimal_places=2, required=required,
        widget=forms.NumberInput(attrs={"step": "0.01"}),
    )


def as_minor(value):
    return None if value is None else int(value * 100)


def as_rubles(value):
    return None if value is None else Decimal(value) / 100


class PeriodForm(forms.Form):
    start = forms.DateField(label="С даты", widget=DATE_WIDGET)
    end = forms.DateField(label="По дату", widget=DATE_WIDGET)

    def clean(self):
        data = super().clean()
        start, end = data.get("start"), data.get("end")
        if start and end and start > end:
            self.add_error("end", "Дата окончания должна быть не раньше начала периода.")
        return data


class StudentForm(forms.Form):
    name = forms.CharField(label="Имя в CRM", max_length=120, required=False)
    platform_student_id = forms.TypedChoiceField(
        label="Аккаунт на платформе", coerce=int, empty_value=None, required=False,
    )
    subject = forms.CharField(label="Предмет", max_length=100, required=False)
    status = forms.ChoiceField(label="Статус", choices=STATUSES, initial="active")
    billing = forms.ChoiceField(label="Формат оплаты", choices=BILLING, initial="hourly")
    rate = rubles_field("Ставка в час, ₽")
    lesson_minutes = forms.IntegerField(label="Обычная длительность одного занятия, мин", required=False,
                                       min_value=1, max_value=1440,
                                       help_text="Используется для расчёта предоплаты, а не для изменения старых занятий.")
    package_lessons = forms.IntegerField(label="Занятий в обычном пакете", required=False, min_value=1, max_value=365,
                                        help_text="Только для предоплаты пакетом. При добавлении оплаты число можно изменить.")
    weekly_minutes = forms.IntegerField(label="Минут в неделю", min_value=0, max_value=10080)
    started_on = forms.DateField(label="Начало занятий", widget=DATE_WIDGET, required=False)
    ended_on = forms.DateField(label="Окончание занятий", widget=DATE_WIDGET, required=False)
    telegram = forms.CharField(label="Telegram", max_length=120, required=False)
    vk = forms.CharField(label="ВКонтакте", max_length=120, required=False)
    phone = forms.CharField(label="Телефон", max_length=60, required=False)
    parent_contact = forms.CharField(label="Контакт родителя", max_length=180, required=False)
    note = forms.CharField(
        label="Личная заметка", max_length=2000, required=False, widget=forms.Textarea(attrs={"rows": 3}),
    )
    revision = forms.IntegerField(min_value=1, required=False, widget=forms.HiddenInput())

    def __init__(self, platform_students, *args, **kwargs):
        super().__init__(*args, **kwargs)
        choices = {student["id"]: student["name"] for student in platform_students}
        attached = self.initial.get("platform_student_id")
        if attached and attached not in choices:
            choices[attached] = self.initial.get("name") or f"Сохранённая связь #{attached}"
        self.fields["platform_student_id"].choices = [("", "Внешний ученик"), *choices.items()]
        for field, source in (("rate", "profile_rate"), ("weekly_minutes", "profile_hours")):
            if self.initial.get(source):
                self.fields[field].disabled = True
                self.fields[field].help_text = "Меняется в учебной карточке ученика."

    def clean(self):
        data = super().clean()
        if not data.get("name"):
            account = data.get("platform_student_id")
            if account:
                data["name"] = dict(self.fields["platform_student_id"].choices)[account]
            else:
                self.add_error("name", "Укажите имя внешнего ученика.")
        return data

    def payload(self):
        data = self.cleaned_data.copy()
        data["rate_minor"] = as_minor(data.pop("rate"))
        for key in ("lesson_minutes", "package_lessons"):
            if self.add_prefix(key) in self.data:
                data[key] = data[key] or 0  # empty input explicitly clears a saved default
            else:
                data.pop(key, None)
        for key in ("started_on", "ended_on"):
            data[key] = data[key].isoformat() if data[key] else ""
        data["revision"] = data["revision"] or 0
        return data


class EntryForm(forms.Form):
    student_id = forms.TypedChoiceField(label="Ученик", coerce=int, empty_value=None)
    occurred_on = forms.DateField(label="Дата", widget=DATE_WIDGET)
    amount = rubles_field("Сумма, ₽", "0.01")
    duration_minutes = forms.IntegerField(label="Длительность, мин", min_value=1, max_value=1440)
    lesson_status = forms.ChoiceField(label="Статус занятия", choices=LESSON_STATUSES)
    category = forms.CharField(label="Категория расхода", max_length=100,
                               widget=forms.TextInput(attrs={"list": "crm-category-options"}))
    payment_method = forms.CharField(label="Способ оплаты", max_length=100, required=False)
    expense_type = forms.ChoiceField(label="Тип расхода", required=False,
                                     choices=[("", "Не указан"), ("recurring", "Постоянный"), ("one_time", "Разовый")])
    purpose = forms.CharField(label="Проект / назначение", max_length=120, required=False)
    note = forms.CharField(label="Комментарий", max_length=2000, required=False,
                           widget=forms.Textarea(attrs={"rows": 3}))
    request_id = forms.UUIDField(required=False, widget=forms.HiddenInput())
    revision = forms.IntegerField(min_value=1, required=False, widget=forms.HiddenInput())

    def __init__(self, kind, students, editing, *args, **kwargs):
        super().__init__(*args, **kwargs)
        self.kind = kind
        self.original_category = self.initial.get("category") if editing else None
        student_field = self.fields["student_id"]
        student_field.choices = [("", "Выберите ученика"), *((s["id"], s["name"]) for s in students)]
        student_field.required = kind != "expense"
        student_field.disabled = editing
        if kind != "expense":
            del self.fields["expense_type"]
            del self.fields["purpose"]
        else:
            self.fields["note"].label = "Описание"
            student_field.label = "Связать с учеником (необязательно)"
            student_field.choices = [("", "Без привязки"), *list(student_field.choices)[1:]]
            self.order_fields(("amount", "occurred_on", "category", "expense_type", "payment_method",
                               "purpose", "student_id", "note"))
        if kind == "lesson":
            self.fields["amount"] = rubles_field("Фиксированная стоимость, ₽", required=False)
            self.fields["amount"].help_text = "Пустое поле даёт расчёт по ставке и длительности."
            del self.fields["payment_method"]
            del self.fields["category"]
        else:
            del self.fields["duration_minutes"]
            del self.fields["lesson_status"]
            if kind == "payment":
                self.fields["occurred_on"].label = "Дата получения оплаты"
                self.fields["amount"].label = "Получено, ₽"
                self.fields["payment_method"].label = "Как поступили деньги"
                self.fields["payment_method"].widget.attrs["placeholder"] = "Например, перевод или наличные"
                del self.fields["category"]
        if editing:
            del self.fields["request_id"]
            self.fields["revision"].required = True
        else:
            del self.fields["revision"]
            self.fields["request_id"].required = True

    def clean_category(self):
        category = self.cleaned_data["category"]
        if category.casefold() in RETIRED_EXPENSE_CATEGORIES and category != self.original_category:
            raise forms.ValidationError("Выберите действующую категорию расхода.")
        return category

    def payload(self):
        data = self.cleaned_data.copy()
        data["kind"] = self.kind
        data["occurred_on"] = data["occurred_on"].isoformat()
        data["amount_minor"] = as_minor(data.pop("amount"))
        if "request_id" in data:
            data["request_id"] = str(data["request_id"])
        return data


class SettingsForm(forms.Form):
    goal = rubles_field("Цель по доходу в месяц, ₽")
    weekly_goal_hours = forms.DecimalField(label="Часов в неделю", min_value=0, max_value=168,
                                         decimal_places=2, widget=forms.NumberInput(attrs={"step": "0.01"}))
    expense_budget = rubles_field("Месячный бюджет расходов, ₽", required=False)

    def payload(self):
        return {"monthly_goal_minor": as_minor(self.cleaned_data["goal"]),
                "weekly_goal_minutes": int((self.cleaned_data["weekly_goal_hours"] * 60).quantize(Decimal(1), rounding=ROUND_HALF_UP)),
                "expense_budget_minor": as_minor(self.cleaned_data["expense_budget"]) or 0}
