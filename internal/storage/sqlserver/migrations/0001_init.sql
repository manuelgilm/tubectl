SET ANSI_NULLS ON;
SET ANSI_PADDING ON;
SET ANSI_WARNINGS ON;
SET ARITHABORT ON;
SET CONCAT_NULL_YIELDS_NULL ON;
SET QUOTED_IDENTIFIER ON;
SET NUMERIC_ROUNDABORT OFF;

CREATE TABLE dbo.videos (
    id                varchar(32)   NOT NULL PRIMARY KEY,
    title             nvarchar(500) NOT NULL CONSTRAINT df_videos_title DEFAULT N'',
    description       nvarchar(max) NOT NULL CONSTRAINT df_videos_description DEFAULT N'',
    channel_id        varchar(64)   NOT NULL CONSTRAINT df_videos_channel_id DEFAULT '',
    published_at      datetime2(0)  NULL,
    transcript_status varchar(20)   NOT NULL CONSTRAINT df_videos_transcript_status DEFAULT 'pending',
    enabled           bit           NOT NULL CONSTRAINT df_videos_enabled DEFAULT 1,
    registered_at     datetime2(0)  NOT NULL CONSTRAINT df_videos_registered_at DEFAULT SYSUTCDATETIME(),
    updated_at        datetime2(0)  NOT NULL CONSTRAINT df_videos_updated_at DEFAULT SYSUTCDATETIME(),
    CONSTRAINT ck_videos_transcript_status
        CHECK (transcript_status IN ('pending','available','unavailable'))
);

CREATE INDEX ix_videos_enabled ON dbo.videos(enabled);

CREATE TABLE dbo.comments (
    id                varchar(100)  NOT NULL PRIMARY KEY,
    video_id          varchar(32)   NOT NULL,
    parent_id         varchar(100)  NULL,
    author_channel_id varchar(64)   NULL,
    author_name       nvarchar(200) NOT NULL,
    body              nvarchar(max) NOT NULL,
    published_at      datetime2(0)  NOT NULL,
    updated_at        datetime2(0)  NOT NULL,
    is_ours           bit           NOT NULL CONSTRAINT df_comments_is_ours DEFAULT 0,
    discovered_at     datetime2(0)  NOT NULL CONSTRAINT df_comments_discovered_at DEFAULT SYSUTCDATETIME(),
    deleted_at        datetime2(0)  NULL,
    CONSTRAINT fk_comments_video
        FOREIGN KEY (video_id) REFERENCES dbo.videos(id)
);

CREATE INDEX ix_comments_video_time
    ON dbo.comments(video_id, published_at DESC, id DESC);
CREATE INDEX ix_comments_parent ON dbo.comments(parent_id);
CREATE INDEX ix_comments_author ON dbo.comments(author_channel_id);

CREATE TABLE dbo.transcripts (
    video_id       varchar(32)  NOT NULL,
    language       varchar(10)  NOT NULL CONSTRAINT df_transcripts_language DEFAULT 'en',
    content        nvarchar(max) NOT NULL,
    content_sha256 char(64)     NOT NULL,
    source         varchar(20)  NOT NULL,
    track_kind     varchar(20)  NOT NULL CONSTRAINT df_transcripts_track_kind DEFAULT '',
    caption_id     varchar(100) NOT NULL CONSTRAINT df_transcripts_caption_id DEFAULT '',
    fetched_at     datetime2(0) NOT NULL CONSTRAINT df_transcripts_fetched_at DEFAULT SYSUTCDATETIME(),
    PRIMARY KEY (video_id, language),
    CONSTRAINT fk_transcripts_video
        FOREIGN KEY (video_id) REFERENCES dbo.videos(id) ON DELETE CASCADE,
    CONSTRAINT ck_transcripts_source
        CHECK (source IN ('owner','public'))
);

CREATE TABLE dbo.reply_jobs (
    comment_id      varchar(100)  NOT NULL PRIMARY KEY,
    state           varchar(20)   NOT NULL,
    draft           nvarchar(max) NULL,
    posted_id       varchar(100)  NULL,
    posted_at       datetime2(0)  NULL,
    model           varchar(100)  NULL,
    prompt_ref      varchar(200)  NULL,
    attempts        int           NOT NULL CONSTRAINT df_reply_jobs_attempts DEFAULT 0,
    next_attempt_at datetime2(0)  NULL,
    last_error      nvarchar(max) NULL,
    created_at      datetime2(0)  NOT NULL CONSTRAINT df_reply_jobs_created_at DEFAULT SYSUTCDATETIME(),
    updated_at      datetime2(0)  NOT NULL CONSTRAINT df_reply_jobs_updated_at DEFAULT SYSUTCDATETIME(),
    CONSTRAINT fk_reply_comment
        FOREIGN KEY (comment_id) REFERENCES dbo.comments(id),
    CONSTRAINT ck_reply_state
        CHECK (state IN ('pending','drafted','posting','posted','failed','skipped'))
);

CREATE INDEX ix_reply_jobs_state ON dbo.reply_jobs(state);
CREATE UNIQUE INDEX ux_reply_posted_id ON dbo.reply_jobs(posted_id)
    WHERE posted_id IS NOT NULL;

CREATE TABLE dbo.reply_attempts (
    id          bigint IDENTITY(1,1) PRIMARY KEY,
    comment_id  varchar(100)  NOT NULL,
    attempt_no  int           NOT NULL,
    state       varchar(20)   NOT NULL,
    model       varchar(100)  NULL,
    prompt_ref  varchar(200)  NULL,
    prompt_text nvarchar(max) NULL,
    draft       nvarchar(max) NULL,
    error_message nvarchar(max) NULL,
    created_at  datetime2(0)  NOT NULL CONSTRAINT df_reply_attempts_created_at DEFAULT SYSUTCDATETIME(),
    CONSTRAINT fk_attempt_comment
        FOREIGN KEY (comment_id) REFERENCES dbo.comments(id)
);

CREATE INDEX ix_reply_attempts_comment
    ON dbo.reply_attempts(comment_id, created_at DESC);

CREATE TABLE dbo.cursors (
    scope             varchar(200) NOT NULL PRIMARY KEY,
    last_published_at datetime2(0)  NOT NULL,
    last_comment_id   varchar(100) NOT NULL,
    updated_at        datetime2(0)  NOT NULL CONSTRAINT df_cursors_updated_at DEFAULT SYSUTCDATETIME()
);

CREATE TABLE dbo.job_runs (
    id          bigint IDENTITY(1,1) PRIMARY KEY,
    run_id      uniqueidentifier NOT NULL,
    job_name    varchar(100) NOT NULL,
    started_at  datetime2(0) NOT NULL,
    finished_at datetime2(0) NULL,
    status      varchar(20)  NOT NULL,
    processed   int NOT NULL CONSTRAINT df_job_runs_processed DEFAULT 0,
    posted      int NOT NULL CONSTRAINT df_job_runs_posted DEFAULT 0,
    failed      int NOT NULL CONSTRAINT df_job_runs_failed DEFAULT 0,
    error_message nvarchar(max) NULL,
    CONSTRAINT ck_job_runs_status
        CHECK (status IN ('running','succeeded','failed'))
);

CREATE UNIQUE INDEX ux_job_runs_run_id ON dbo.job_runs(run_id);
CREATE INDEX ix_job_runs_started ON dbo.job_runs(started_at DESC);
