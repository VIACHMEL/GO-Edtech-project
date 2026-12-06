ALTER TABLE crm_settings
    ADD COLUMN expense_budget_minor bigint CHECK (expense_budget_minor BETWEEN 0 AND 10000000000);

ALTER TABLE crm_entries
    ADD COLUMN expense_type text NOT NULL DEFAULT '' CHECK (expense_type IN ('', 'recurring', 'one_time')),
    ADD COLUMN purpose text NOT NULL DEFAULT '' CHECK (char_length(purpose) <= 120),
    ADD CHECK (kind = 'expense' OR (expense_type = '' AND purpose = ''));
