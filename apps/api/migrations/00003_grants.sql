-- +goose Up
-- Create least-privilege roles as NOLOGIN if absent (enable login once out-of-band in Neon).
-- +goose StatementBegin
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'skillradar_api') THEN
        CREATE ROLE skillradar_api NOLOGIN;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'skillradar_etl') THEN
        CREATE ROLE skillradar_etl NOLOGIN;
    END IF;
END
$$;
-- +goose StatementEnd

GRANT USAGE ON SCHEMA public TO skillradar_api, skillradar_etl;

-- API role: read-only on analytics/taxonomy/jobs; CRUD on user workspace
GRANT SELECT ON roles, skills, skill_aliases, skill_implications, jobs, job_skills, sync_logs,
                mv_analytics_window, mv_job_stats, mv_skill_demand, goose_db_version TO skillradar_api;
GRANT SELECT, INSERT, UPDATE, DELETE ON users, refresh_tokens, user_skills,
                user_bookmarks, user_analysis_history TO skillradar_api;
GRANT USAGE ON SEQUENCE user_analysis_history_id_seq TO skillradar_api;

-- ETL role: read taxonomy; CRUD on jobs/job_skills/sync_logs; MAINTAIN (refresh) MVs (PG17+)
GRANT SELECT ON roles, skills, skill_aliases, skill_implications, goose_db_version TO skillradar_etl;
GRANT SELECT, INSERT, UPDATE, DELETE ON jobs, job_skills, sync_logs TO skillradar_etl;
GRANT USAGE ON SEQUENCE jobs_id_seq, sync_logs_id_seq TO skillradar_etl;
GRANT MAINTAIN ON mv_analytics_window, mv_job_stats, mv_skill_demand TO skillradar_etl;

-- +goose Down
REVOKE ALL ON ALL TABLES IN SCHEMA public FROM skillradar_api, skillradar_etl;
REVOKE ALL ON ALL SEQUENCES IN SCHEMA public FROM skillradar_api, skillradar_etl;
REVOKE MAINTAIN ON mv_analytics_window, mv_job_stats, mv_skill_demand FROM skillradar_etl;
REVOKE USAGE ON SCHEMA public FROM skillradar_api, skillradar_etl;
