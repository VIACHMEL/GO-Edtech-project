CREATE TABLE reminder_operations (
    assignment_id BIGINT NOT NULL REFERENCES assignments(id) ON DELETE CASCADE,
    operation_id UUID NOT NULL,
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'sent', 'unavailable', 'rate_limited')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (assignment_id, operation_id)
);

CREATE INDEX reminder_operations_cooldown ON reminder_operations (assignment_id, created_at)
    WHERE status IN ('pending', 'sent');
