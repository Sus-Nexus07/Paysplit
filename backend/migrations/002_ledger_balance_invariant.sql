-- Enforce double-entry accounting invariant at the PostgreSQL transaction boundary.
-- Every ledger_transaction must have at least 2 entries and SUM(debit) = SUM(credit).

CREATE OR REPLACE FUNCTION enforce_ledger_transaction_balance()
RETURNS TRIGGER AS $$
DECLARE
    tx_id UUID;
    debit_sum BIGINT;
    credit_sum BIGINT;
    entry_count INTEGER;
BEGIN
    tx_id := COALESCE(NEW.transaction_id, OLD.transaction_id);

    SELECT
        COALESCE(SUM(CASE WHEN entry_type = 'debit' THEN amount_kobo ELSE 0 END), 0),
        COALESCE(SUM(CASE WHEN entry_type = 'credit' THEN amount_kobo ELSE 0 END), 0),
        COUNT(*)
    INTO debit_sum, credit_sum, entry_count
    FROM ledger_entries
    WHERE transaction_id = tx_id;

    IF entry_count < 2 THEN
        RAISE EXCEPTION 'ledger transaction % must have at least 2 entries (got %)', tx_id, entry_count;
    END IF;

    IF debit_sum <> credit_sum THEN
        RAISE EXCEPTION 'ledger transaction % unbalanced: debits (%) <> credits (%)', tx_id, debit_sum, credit_sum;
    END IF;

    RETURN NULL;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_enforce_ledger_balance ON ledger_entries;

CREATE CONSTRAINT TRIGGER trg_enforce_ledger_balance
AFTER INSERT OR UPDATE OR DELETE ON ledger_entries
DEFERRABLE INITIALLY DEFERRED
FOR EACH ROW
EXECUTE FUNCTION enforce_ledger_transaction_balance();
