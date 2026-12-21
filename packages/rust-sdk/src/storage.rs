//! Contract storage entries and historical snapshots.
//!
//! Covers the `Storage` and `Snapshots` tags of `docs/openapi.yaml`
//! (`/api/v1/contracts/{id}/storage` and `/api/v1/contracts/{id}/snapshot`).

use crate::client::ClientConfig;
use crate::error::Error;
use crate::macros::endpoints;
use crate::request::{contract_id, RequestSpec};
use crate::types::{
    ContractSnapshot, Durability, Network, StorageEntry, StoragePage, StorageStatus,
};

/// Filters for [`crate::Client::list_contract_storage`].
#[derive(Debug, Clone, Default, PartialEq, Eq)]
pub struct ListContractStorageParams {
    /// Opaque cursor from a previous page.
    pub cursor: Option<String>,
    /// Page size (`1..=200`, default 50).
    pub limit: Option<u32>,
    /// Restrict to one network.
    pub network: Option<Network>,
    /// Storage durability filter.
    pub durability: Option<Durability>,
    /// Lifecycle status filter.
    pub status: Option<StorageStatus>,
}

impl ListContractStorageParams {
    /// Sets the pagination cursor.
    pub fn cursor(mut self, cursor: impl Into<String>) -> Self {
        self.cursor = Some(cursor.into());
        self
    }

    /// Sets the page size.
    pub fn limit(mut self, limit: u32) -> Self {
        self.limit = Some(limit);
        self
    }

    /// Restricts the page to one network.
    pub fn network(mut self, network: Network) -> Self {
        self.network = Some(network);
        self
    }

    /// Filters by storage durability.
    pub fn durability(mut self, durability: Durability) -> Self {
        self.durability = Some(durability);
        self
    }

    /// Filters by lifecycle status.
    pub fn status(mut self, status: StorageStatus) -> Self {
        self.status = Some(status);
        self
    }
}

/// Parameters for [`crate::Client::get_contract_snapshot`].
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub struct GetContractSnapshotParams {
    /// Ledger to snap; must be greater than zero.
    pub ledger: i32,
}

impl GetContractSnapshotParams {
    /// Creates snapshot parameters for `ledger`.
    pub fn new(ledger: i32) -> Self {
        Self { ledger }
    }
}

pub(crate) fn list_request(
    _config: &ClientConfig,
    id: &str,
    params: &ListContractStorageParams,
) -> Result<RequestSpec, Error> {
    Ok(
        RequestSpec::get(format!("/api/v1/contracts/{}/storage", contract_id(id)?))
            .query_opt("cursor", params.cursor.as_deref())
            .query_opt("limit", params.limit)
            .query_opt("network", params.network.map(Network::as_str))
            .query_opt("durability", params.durability.map(Durability::as_str))
            .query_opt("status", params.status.map(StorageStatus::as_str)),
    )
}

pub(crate) fn snapshot_request(
    _config: &ClientConfig,
    id: &str,
    params: &GetContractSnapshotParams,
) -> Result<RequestSpec, Error> {
    if params.ledger <= 0 {
        return Err(Error::InvalidRequest(
            "snapshot ledger must be greater than zero".into(),
        ));
    }
    Ok(
        RequestSpec::get(format!("/api/v1/contracts/{}/snapshot", contract_id(id)?))
            .query_opt("ledger", Some(params.ledger)),
    )
}

endpoints! {
    /// Lists storage entries for a contract.
    ///
    /// `GET /api/v1/contracts/{id}/storage`.
    fn list_contract_storage(
        id: &str,
        params: &ListContractStorageParams,
    ) -> StoragePage = list_request;

    /// Snapshots a contract's storage at a historical ledger.
    ///
    /// `GET /api/v1/contracts/{id}/snapshot`.
    fn get_contract_snapshot(
        id: &str,
        params: &GetContractSnapshotParams,
    ) -> ContractSnapshot = snapshot_request;
}

/// Convenience accessor mirroring the decoded `key` on a [`StorageEntry`].
impl StorageEntry {
    /// The decoded key, if the indexer could decode it.
    pub fn decoded_key(&self) -> Option<&serde_json::Value> {
        self.key_decoded.as_ref()
    }

    /// The decoded value, if the indexer could decode it.
    pub fn decoded_value(&self) -> Option<&serde_json::Value> {
        self.value_decoded.as_ref()
    }

    /// Remaining lifetime of this entry relative to `reference_ledger`.
    ///
    /// `reference_ledger` must be a positive ledger sequence; non-positive
    /// values are treated as an unavailable reference, yielding
    /// [`StorageLifetime::Unknown`].
    pub fn lifetime(&self, reference_ledger: i64) -> StorageLifetime {
        StorageLifetime::from_ledgers(Some(self.live_until_ledger), Some(reference_ledger))
    }
}

/// Remaining lifetime of a storage entry relative to a reference ledger.
///
/// Soroban entries are live through `live_until_ledger` inclusive: an entry
/// whose expiry equals the reference ledger is still live with zero ledgers
/// remaining, and expires once the reference ledger moves past it.
///
/// ```
/// use sorolens_sdk::StorageLifetime;
///
/// assert_eq!(
///     StorageLifetime::from_ledgers(Some(1_000), Some(900)),
///     StorageLifetime::Remaining(100)
/// );
/// assert_eq!(
///     StorageLifetime::from_ledgers(Some(900), Some(1_000)),
///     StorageLifetime::Expired
/// );
/// assert_eq!(
///     StorageLifetime::from_ledgers(Some(1_000), None),
///     StorageLifetime::Unknown
/// );
/// ```
#[derive(Debug, Clone, Copy, PartialEq, Eq, Hash)]
pub enum StorageLifetime {
    /// The expiry or reference ledger is missing or not a valid ledger.
    Unknown,
    /// The entry has expired at the reference ledger.
    Expired,
    /// The entry is still live for this many more ledgers; `0` means it
    /// expires at the reference ledger.
    Remaining(u64),
}

impl StorageLifetime {
    /// Computes a storage entry's lifetime from its optional expiry ledger and
    /// an optional reference ledger.
    ///
    /// Returns [`StorageLifetime::Unknown`] when the expiry is missing or when
    /// the reference is missing or non-positive. The subtraction is performed
    /// in a wider integer so extreme `i64` values never wrap around.
    pub fn from_ledgers(expires_at_ledger: Option<i64>, reference_ledger: Option<i64>) -> Self {
        let Some(reference) = reference_ledger.filter(|ledger| *ledger > 0) else {
            return Self::Unknown;
        };
        let Some(expires_at) = expires_at_ledger else {
            return Self::Unknown;
        };
        if expires_at < reference {
            return Self::Expired;
        }
        // `expires_at >= reference > 0`, so the difference fits in `u64`;
        // widening first also makes overflow impossible for any `i64` inputs.
        let remaining = (i128::from(expires_at) - i128::from(reference)) as u64;
        Self::Remaining(remaining)
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn list_request_encodes_durability_and_status() {
        let config = ClientConfig::default();
        let params = ListContractStorageParams::default()
            .durability(Durability::Persistent)
            .status(StorageStatus::Live);
        let spec = list_request(&config, "CABC", &params).unwrap();
        assert_eq!(spec.path, "/api/v1/contracts/CABC/storage");
        assert_eq!(
            spec.query,
            vec![
                ("durability".to_string(), "persistent".to_string()),
                ("status".to_string(), "live".to_string()),
            ]
        );
    }

    #[test]
    fn snapshot_request_requires_a_positive_ledger() {
        let config = ClientConfig::default();
        let err =
            snapshot_request(&config, "CABC", &GetContractSnapshotParams::new(0)).unwrap_err();
        assert!(matches!(err, Error::InvalidRequest(_)));

        let spec = snapshot_request(&config, "CABC", &GetContractSnapshotParams::new(42)).unwrap();
        assert_eq!(spec.path, "/api/v1/contracts/CABC/snapshot");
        assert_eq!(spec.query, vec![("ledger".to_string(), "42".to_string())]);
    }

    fn storage_entry(live_until_ledger: i64) -> StorageEntry {
        use chrono::{TimeZone, Utc};

        StorageEntry {
            contract_id: "CAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAABSC4".to_string(),
            network: Network::Testnet,
            key_xdr: "AAAABg==".to_string(),
            key_decoded: Some(serde_json::json!({ "symbol": "balance" })),
            value_xdr: "AAAABw==".to_string(),
            value_decoded: Some(serde_json::json!({ "amount": "1000" })),
            durability: Durability::Persistent,
            live_until_ledger,
            last_modified_ledger: 1_234_600,
            status: StorageStatus::Live,
            last_seen_at: Utc.with_ymd_and_hms(2026, 1, 15, 11, 0, 5).unwrap(),
        }
    }

    #[test]
    fn lifetime_covers_equal_older_and_missing_references() {
        let entry = storage_entry(2_000_000);

        assert_eq!(
            entry.lifetime(2_000_000),
            StorageLifetime::Remaining(0),
            "the expiry ledger is inclusive"
        );
        assert_eq!(
            entry.lifetime(2_000_001),
            StorageLifetime::Expired,
            "a reference past the expiry is expired"
        );
        assert_eq!(entry.lifetime(1_999_988), StorageLifetime::Remaining(12));

        assert_eq!(
            entry.lifetime(0),
            StorageLifetime::Unknown,
            "zero is not a valid reference ledger"
        );
        assert_eq!(entry.lifetime(-1), StorageLifetime::Unknown);
        assert_eq!(
            StorageLifetime::from_ledgers(Some(2_000_000), None),
            StorageLifetime::Unknown
        );
        assert_eq!(
            StorageLifetime::from_ledgers(None, Some(2_000_000)),
            StorageLifetime::Unknown
        );
        assert_eq!(
            StorageLifetime::from_ledgers(None, None),
            StorageLifetime::Unknown
        );
    }

    #[test]
    fn lifetime_handles_integer_boundaries_without_wraparound() {
        assert_eq!(
            StorageLifetime::from_ledgers(Some(i64::MAX), Some(i64::MAX)),
            StorageLifetime::Remaining(0)
        );
        assert_eq!(
            StorageLifetime::from_ledgers(Some(i64::MAX), Some(i64::MAX - 1)),
            StorageLifetime::Remaining(1)
        );
        assert_eq!(
            StorageLifetime::from_ledgers(Some(i64::MAX), Some(1)),
            StorageLifetime::Remaining((i64::MAX - 1) as u64)
        );
        assert_eq!(
            StorageLifetime::from_ledgers(Some(i64::MIN), Some(i64::MAX)),
            StorageLifetime::Expired
        );
        assert_eq!(
            StorageLifetime::from_ledgers(Some(i64::MIN), Some(1)),
            StorageLifetime::Expired
        );
        assert_eq!(
            StorageLifetime::from_ledgers(Some(1), Some(i64::MAX)),
            StorageLifetime::Expired
        );
    }

    #[test]
    fn lifetime_reads_deterministic_wire_fixture() {
        let json = r#"{
            "contract_id": "CAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAABSC4",
            "network": "testnet",
            "key_xdr": "AAAABg==",
            "key_decoded": { "symbol": "balance" },
            "value_xdr": "AAAABw==",
            "value_decoded": { "amount": "1000" },
            "durability": "persistent",
            "live_until_ledger": 2000000,
            "last_modified_ledger": 1234600,
            "status": "live",
            "last_seen_at": "2026-01-15T11:00:05Z"
        }"#;
        let entry: StorageEntry = serde_json::from_str(json).unwrap();
        assert_eq!(
            entry.lifetime(1_234_600),
            StorageLifetime::Remaining(765_400)
        );
        assert_eq!(entry.lifetime(2_000_000), StorageLifetime::Remaining(0));
        assert_eq!(entry.lifetime(2_000_001), StorageLifetime::Expired);
    }
}
