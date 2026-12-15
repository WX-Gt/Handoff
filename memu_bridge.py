"""Long-lived local memU adapter. stdin/stdout are private to the Go parent."""
import asyncio
import hashlib
import json
import os
import re
import sys
from pathlib import Path

from memu import MemoryService


class LocalFeatures:
    """Offline lexical vectors, not a pretrained language model."""
    embed_model = "handoff-lexical-v1"

    async def embed(self, inputs):
        rows = []
        for text in inputs:
            row = [0.0] * 1024
            for word in re.findall(r"[a-z0-9_]+|[\u3400-\u9fff]+", text.lower()):
                terms = [word] if word.isascii() else [word[i:i+2] for i in range(len(word)-1)]
                for term in set(terms):
                    idx = int.from_bytes(hashlib.blake2s(term.encode(), digest_size=2).digest(), "big")
                    row[idx % 1024] += 1 if idx < 32768 else -1
            if not any(row):
                row[0] = 1
            rows.append(row)
        return rows, None


class OfflineMemory(MemoryService):
    def _get_embedding_client(self, profile=None):
        return LocalFeatures()


def service(data):
    mode = os.environ.get("HANDOFF_MEMU", "")
    online = mode == "semantic"
    profiles = None
    if online:
        profiles = {"default": {
            "api_key": os.environ["HANDOFF_EMBEDDING_KEY"],
            "base_url": os.environ.get("HANDOFF_EMBEDDING_URL", "https://api.openai.com/v1"),
            "embed_model": os.environ.get("HANDOFF_EMBEDDING_MODEL", "text-embedding-3-small"),
        }}
    model = profiles["default"]["embed_model"] if online else LocalFeatures.embed_model
    name = hashlib.sha256(model.encode()).hexdigest()[:16]
    db = Path(data).resolve() / f"experience-{name}.sqlite3"
    cls = MemoryService if online else OfflineMemory
    return cls(database_config={"metadata_store": {"provider": "sqlite", "dsn": "sqlite:///" + db.as_posix()}},
               embedding_profiles=profiles, progressive_retrieve_config={"resource": {"enabled": False}})


async def main():
    svc = service(sys.argv[1])
    indexed = {}
    for line in sys.stdin.buffer:
        try:
            request = json.loads(line)
            scope = {"user_id": request["project"], "agent_id": request["lane"]}
            # Handoff names include both the delivery version and the approval
            # revision. A new process can safely re-commit these idempotently.
            seen = indexed.setdefault((request["project"], request["lane"]), set())
            pending = [f for f in request["files"] if f["name"] not in seen]
            if pending:
                await svc.commit_results(recall_files=pending, user=scope)
                seen.update(f["name"] for f in pending)
            hits = await svc.progressive_retrieve(query=request["query"], where=scope)
            scores = {f["name"]: f["score"] for f in hits["files"]}
            print(json.dumps({"scores": scores}, allow_nan=False), flush=True)
        except Exception as exc:
            print(json.dumps({"error": type(exc).__name__}), flush=True)


if __name__ == "__main__":
    asyncio.run(main())
