CREATE TABLE videos (
    id                varchar(32)  PRIMARY KEY,
    title             varchar(500) NOT NULL DEFAULT '',
    description       text         NOT NULL DEFAULT '',
    channel_id        varchar(64)  NOT NULL DEFAULT '',
    published_at      timestamptz  NULL,
    transcript_status varchar(20)  NOT NULL DEFAULT 'pending',
    enabled           boolean      NOT NULL DEFAULT true,
    registered_at     timestamptz  NOT NULL DEFAULT now(),
    updated_at        timestamptz  NOT NULL DEFAULT now(),
    CONSTRAINT ck_videos_transcript_status
        CHECK (transcript_status IN ('pending', 'available', 'unavailable'))
);

CREATE INDEX ix_videos_enabled ON videos (enabled);

CREATE TABLE comments (
    id                varchar(100) PRIMARY KEY,
    video_id          varchar(32)  NOT NULL REFERENCES videos (id),
    parent_id         varchar(100) NULL,
    author_channel_id varchar(64)  NULL,
    author_name       varchar(200) NOT NULL,
    body              text         NOT NULL,
    published_at      timestamptz  NOT NULL,
    updated_at        timestamptz  NOT NULL,
    is_ours           boolean      NOT NULL DEFAULT false,
    discovered_at     timestamptz  NOT NULL DEFAULT now(),
    deleted_at        timestamptz  NULL
);

CREATE INDEX ix_comments_video_time
    ON comments (video_id, published_at DESC, id DESC);
CREATE INDEX ix_comments_parent ON comments (parent_id);
CREATE INDEX ix_comments_author ON comments (author_channel_id);

CREATE TABLE transcripts (
    video_id       varchar(32)  NOT NULL REFERENCES videos (id) ON DELETE CASCADE,
    language       varchar(10)  NOT NULL DEFAULT 'en',
    content        text         NOT NULL,
    content_sha256 char(64)     NOT NULL,
    source         varchar(20)  NOT NULL,
    track_kind     varchar(20)  NOT NULL DEFAULT '',
    caption_id     varchar(100) NOT NULL DEFAULT '',
    fetched_at     timestamptz  NOT NULL DEFAULT now(),
    PRIMARY KEY (video_id, language),
    CONSTRAINT ck_transcripts_source
        CHECK (source IN ('owner', 'public'))
);

CREATE TABLE reply_jobs (
    comment_id      varchar(100) PRIMARY KEY REFERENCES comments (id),
    state           varchar(20)  NOT NULL,
    draft           text         NULL,
    posted_id       varchar(100) NULL,
    posted_at       timestamptz  NULL,
    model           varchar(100) NULL,
    prompt_ref      varchar(200) NULL,
    attempts        int          NOT NULL DEFAULT 0,
    next_attempt_at timestamptz  NULL,
    last_error      text         NULL,
    created_at      timestamptz  NOT NULL DEFAULT now(),
    updated_at      timestamptz  NOT NULL DEFAULT now(),
    CONSTRAINT ck_reply_state
        CHECK (state IN ('pending', 'drafted', 'posting', 'posted', 'failed', 'skipped'))
);

CREATE INDEX ix_reply_jobs_state ON reply_jobs (state);
CREATE UNIQUE INDEX ux_reply_posted_id ON reply_jobs (posted_id)
    WHERE posted_id IS NOT NULL;

CREATE TABLE reply_attempts (
    id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    comment_id    varchar(100) NOT NULL REFERENCES comments (id),
    attempt_no    int          NOT NULL,
    state         varchar(20)  NOT NULL,
    model         varchar(100) NULL,
    prompt_ref    varchar(200) NULL,
    prompt_text   text         NULL,
    draft         text         NULL,
    error_message text         NULL,
    created_at    timestamptz  NOT NULL DEFAULT now()
);

CREATE INDEX ix_reply_attempts_comment
    ON reply_attempts (comment_id, created_at DESC);

CREATE TABLE cursors (
    scope             varchar(200) PRIMARY KEY,
    last_published_at timestamptz  NOT NULL,
    last_comment_id   varchar(100) NOT NULL,
    updated_at        timestamptz  NOT NULL DEFAULT now()
);

CREATE TABLE job_runs (
    id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    run_id        uuid         NOT NULL,
    job_name      varchar(100) NOT NULL,
    started_at    timestamptz  NOT NULL,
    finished_at   timestamptz  NULL,
    status        varchar(20)  NOT NULL,
    processed     int          NOT NULL DEFAULT 0,
    posted        int          NOT NULL DEFAULT 0,
    failed        int          NOT NULL DEFAULT 0,
    error_message text         NULL,
    CONSTRAINT ck_job_runs_status
        CHECK (status IN ('running', 'succeeded', 'failed'))
);

CREATE UNIQUE INDEX ux_job_runs_run_id ON job_runs (run_id);
CREATE INDEX ix_job_runs_started ON job_runs (started_at DESC);
