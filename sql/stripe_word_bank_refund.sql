-- 单词库：退款伪装路径（config_item = 退款路径）
-- config_item 用 UNHEX 写入，避免客户端编码把中文弄乱
-- 正确 UTF-8：退款路径 = E98080E6ACBEE8B7AFE5BE84
-- 执行前建议：SET NAMES utf8mb4;

SET NAMES utf8mb4;

INSERT INTO stripe_word_banks (name, usage_count, config_item, created_by, updated_by, created_at, updated_at)
SELECT '/refund_page', 0, CONVERT(UNHEX('E98080E6ACBEE8B7AFE5BE84') USING utf8mb4), 'admin', 'admin', NOW(), NOW()
WHERE NOT EXISTS (SELECT 1 FROM stripe_word_banks WHERE name = '/refund_page');

INSERT INTO stripe_word_banks (name, usage_count, config_item, created_by, updated_by, created_at, updated_at)
SELECT '/refund-view', 0, CONVERT(UNHEX('E98080E6ACBEE8B7AFE5BE84') USING utf8mb4), 'admin', 'admin', NOW(), NOW()
WHERE NOT EXISTS (SELECT 1 FROM stripe_word_banks WHERE name = '/refund-view');

INSERT INTO stripe_word_banks (name, usage_count, config_item, created_by, updated_by, created_at, updated_at)
SELECT '/pay-refund', 0, CONVERT(UNHEX('E98080E6ACBEE8B7AFE5BE84') USING utf8mb4), 'admin', 'admin', NOW(), NOW()
WHERE NOT EXISTS (SELECT 1 FROM stripe_word_banks WHERE name = '/pay-refund');

INSERT INTO stripe_word_banks (name, usage_count, config_item, created_by, updated_by, created_at, updated_at)
SELECT '/money-back', 0, CONVERT(UNHEX('E98080E6ACBEE8B7AFE5BE84') USING utf8mb4), 'admin', 'admin', NOW(), NOW()
WHERE NOT EXISTS (SELECT 1 FROM stripe_word_banks WHERE name = '/money-back');

INSERT INTO stripe_word_banks (name, usage_count, config_item, created_by, updated_by, created_at, updated_at)
SELECT '/refund-next', 0, CONVERT(UNHEX('E98080E6ACBEE8B7AFE5BE84') USING utf8mb4), 'admin', 'admin', NOW(), NOW()
WHERE NOT EXISTS (SELECT 1 FROM stripe_word_banks WHERE name = '/refund-next');

INSERT INTO stripe_word_banks (name, usage_count, config_item, created_by, updated_by, created_at, updated_at)
SELECT '/charge-back', 0, CONVERT(UNHEX('E98080E6ACBEE8B7AFE5BE84') USING utf8mb4), 'admin', 'admin', NOW(), NOW()
WHERE NOT EXISTS (SELECT 1 FROM stripe_word_banks WHERE name = '/charge-back');

INSERT INTO stripe_word_banks (name, usage_count, config_item, created_by, updated_by, created_at, updated_at)
SELECT '/refund-ok', 0, CONVERT(UNHEX('E98080E6ACBEE8B7AFE5BE84') USING utf8mb4), 'admin', 'admin', NOW(), NOW()
WHERE NOT EXISTS (SELECT 1 FROM stripe_word_banks WHERE name = '/refund-ok');

INSERT INTO stripe_word_banks (name, usage_count, config_item, created_by, updated_by, created_at, updated_at)
SELECT '/back-pay', 0, CONVERT(UNHEX('E98080E6ACBEE8B7AFE5BE84') USING utf8mb4), 'admin', 'admin', NOW(), NOW()
WHERE NOT EXISTS (SELECT 1 FROM stripe_word_banks WHERE name = '/back-pay');

INSERT INTO stripe_word_banks (name, usage_count, config_item, created_by, updated_by, created_at, updated_at)
SELECT '/undo-pay', 0, CONVERT(UNHEX('E98080E6ACBEE8B7AFE5BE84') USING utf8mb4), 'admin', 'admin', NOW(), NOW()
WHERE NOT EXISTS (SELECT 1 FROM stripe_word_banks WHERE name = '/undo-pay');

INSERT INTO stripe_word_banks (name, usage_count, config_item, created_by, updated_by, created_at, updated_at)
SELECT '/refund-in', 0, CONVERT(UNHEX('E98080E6ACBEE8B7AFE5BE84') USING utf8mb4), 'admin', 'admin', NOW(), NOW()
WHERE NOT EXISTS (SELECT 1 FROM stripe_word_banks WHERE name = '/refund-in');
