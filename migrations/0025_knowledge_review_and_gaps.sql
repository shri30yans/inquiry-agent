ALTER TABLE public.knowledge_items ADD COLUMN review_by date;

CREATE TABLE public.knowledge_unanswered_questions (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    org_id uuid NOT NULL,
    last_conversation_id uuid NOT NULL,
    question text NOT NULL,
    question_key text GENERATED ALWAYS AS (lower(regexp_replace(trim(question), '\s+', ' ', 'g'))) STORED,
    repeat_count integer DEFAULT 1 NOT NULL,
    dismissed_at timestamptz,
    created_at timestamptz DEFAULT now() NOT NULL,
    updated_at timestamptz DEFAULT now() NOT NULL,
    CONSTRAINT knowledge_unanswered_pk PRIMARY KEY (org_id,id),
    CONSTRAINT knowledge_unanswered_id_unique UNIQUE (id),
    CONSTRAINT knowledge_unanswered_org_fk FOREIGN KEY (org_id) REFERENCES public.organizations(id) ON DELETE CASCADE,
    CONSTRAINT knowledge_unanswered_conversation_fk FOREIGN KEY (org_id,last_conversation_id) REFERENCES public.conversations(org_id,id) ON DELETE CASCADE,
    CONSTRAINT knowledge_unanswered_question_check CHECK (char_length(trim(question)) BETWEEN 1 AND 2000),
    CONSTRAINT knowledge_unanswered_repeat_count_check CHECK (repeat_count > 0)
);
CREATE UNIQUE INDEX knowledge_unanswered_active_question_idx ON public.knowledge_unanswered_questions(org_id,question_key) WHERE dismissed_at IS NULL;
CREATE INDEX knowledge_unanswered_org_updated_idx ON public.knowledge_unanswered_questions(org_id,updated_at DESC);
