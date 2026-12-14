-- +goose Up
CREATE MATERIALIZED VIEW mv_analytics_window AS
SELECT 1 AS id, NOW() AS window_end, NOW() - INTERVAL '90 days' AS window_start;
CREATE UNIQUE INDEX uq_mv_analytics_window ON mv_analytics_window (id);

CREATE MATERIALIZED VIEW mv_job_stats AS
WITH active AS (
    SELECT j.id,
           j.role_id,
           j.experience_level,
           j.work_mode,
           j.location,
           EXISTS (
               SELECT 1
               FROM job_skills js
               JOIN skills s ON s.id = js.skill_id AND s.is_active
               WHERE js.job_id = j.id
           ) AS has_skills
    FROM jobs j
    CROSS JOIN mv_analytics_window w
    WHERE j.last_seen_at BETWEEN w.window_start AND w.window_end
)
SELECT role_id,
       experience_level,
       work_mode,
       location,
       COUNT(*)::INT                           AS job_count,
       COUNT(*) FILTER (WHERE has_skills)::INT AS analyzed_job_count
FROM active
GROUP BY role_id, experience_level, work_mode, location;
CREATE UNIQUE INDEX uq_mv_job_stats ON mv_job_stats (role_id, experience_level, work_mode, location);

CREATE MATERIALIZED VIEW mv_skill_demand AS
SELECT j.role_id,
       j.experience_level,
       js.skill_id,
       COUNT(*)::INT AS demand_count
FROM jobs j
JOIN job_skills js ON js.job_id = j.id
JOIN skills s      ON s.id = js.skill_id AND s.is_active
CROSS JOIN mv_analytics_window w
WHERE j.last_seen_at BETWEEN w.window_start AND w.window_end
GROUP BY j.role_id, j.experience_level, js.skill_id;
CREATE UNIQUE INDEX uq_mv_skill_demand ON mv_skill_demand (role_id, experience_level, skill_id);

-- +goose Down
DROP MATERIALIZED VIEW IF EXISTS mv_skill_demand;
DROP MATERIALIZED VIEW IF EXISTS mv_job_stats;
DROP MATERIALIZED VIEW IF EXISTS mv_analytics_window;
