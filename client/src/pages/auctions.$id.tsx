import { useContext, useEffect, useRef, useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { createFileRoute, useNavigate } from "@tanstack/react-router";
import { apiUrl } from "../config/api";
import { AuthContext } from "../context/auth-context-def";
import AuctionDetailView, {
  type AuctionDetailBid,
  type AuctionDetailListing,
} from "../components/auction/AuctionDetailView";

type ListingResponse = { data?: AuctionDetailListing | null };
type BidResponse = {
  data?: Array<{
    id: string;
    bid_amount: number;
    bidder_id?: string | null;
    created_at: string;
  }>;
};


type AuctionDetailData = {
  listing: AuctionDetailListing;
  bids: AuctionDetailBid[];
};

type PendingBid = { requestId: string; amount: number; raiseOwnBid: boolean };
type BidAttempt = {
  amount: number | null;
  auction_status: string;
  final_price: number;
  won: boolean;
  can_retry: boolean;
};

function readPendingBid(key: string): PendingBid | null {
  try {
    const bid = JSON.parse(sessionStorage.getItem(key) ?? "null") as PendingBid | null;
    if (bid && /^[\da-f-]{36}$/i.test(bid.requestId) &&
        Number.isSafeInteger(bid.amount) && bid.amount > 0 && typeof bid.raiseOwnBid === "boolean") {
      return bid;
    }
  } catch {
    // The in-memory attempt still protects the current page if storage is unavailable.
  }
  return null;
}

async function fetchAuctionDetail(
  id: string,
  signal: AbortSignal,
): Promise<AuctionDetailData> {
  const auctionId = encodeURIComponent(id);

  const [listingRes, bidsRes] = await Promise.all([
    fetch(apiUrl(`/auctions/${auctionId}`), {
      credentials: "include",
      signal,
    }),
    fetch(apiUrl(`/auctions/${auctionId}/bids`), {
      credentials: "include",
      signal,
    }),
  ]);

  if (!listingRes.ok) {
    throw new Error(`商品查詢失敗 (${listingRes.status})`);
  }

  if (!bidsRes.ok) {
    throw new Error(`出價紀錄查詢失敗 (${bidsRes.status})`);
  }

  const listingPayload =
    (await listingRes.json()) as ListingResponse;

  const bidsPayload =
    (await bidsRes.json()) as BidResponse;

  if (!listingPayload.data) {
    throw new Error("找不到拍賣商品");
  }

  const bids: AuctionDetailBid[] = (
    Array.isArray(bidsPayload.data) ? bidsPayload.data : []
  ).map((bid) => ({
    id: bid.id,
    amount: bid.bid_amount,
    bidder_label: bid.bidder_id
      ? `玩家 ${bid.bidder_id.slice(0, 8)}…`
      : "冒險者",
    created_at: bid.created_at,
  }));

  return {
    listing: listingPayload.data,
    bids,
  };
}



function AuctionDetailRoute() {
  const { id } = Route.useParams();
  const userId = useContext(AuthContext)?.userInfo?.id;
  return <AuctionDetailPage key={`${id}:${userId ?? ""}`} id={id} userId={userId} />;
}

function AuctionDetailPage({ id, userId }: { id: string; userId?: string }) {
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const storageKey = `auction-bid:${userId}:${id}`;
  const auctionPath = `/auctions/${encodeURIComponent(id)}`;

  const [isSubmitting, setIsSubmitting] = useState(false);
  const [bidError, setBidError] = useState("");
  const [acceptedBid, setAcceptedBid] = useState<number | null>(null);
  const [pending, setPending] = useState(() => userId ? readPendingBid(storageKey) : null);
  const [retryAllowed, setRetryAllowed] = useState(false);
  const [settlement, setSettlement] = useState<{ won: boolean; price: number } | null>(null);
  const bidInFlight = useRef(false);
  const rejectedBid = useRef("");

  const auctionQuery = useQuery({
    queryKey: ["auction", id],
    queryFn: ({ signal }) => fetchAuctionDetail(id, signal),
    staleTime: 0,
    refetchOnWindowFocus: true,
    refetchInterval: ({ state }) => {
      const listing = state.data?.listing;
      if (listing?.status !== "active") return false;
      const remaining = Date.parse(listing.end_time) - Date.now();
      return Math.min(30000, Math.max(3000, remaining));
    },
    refetchIntervalInBackground: true,
  });

  // SSE 訂閱：收到競標事件後重新查詢
  useEffect(() => {
    const queryKey = ["auction", id];

    const eventSource = new EventSource(
      apiUrl(`/auctions/${encodeURIComponent(id)}/stream`),
      { withCredentials: true },
    );

    eventSource.onopen = () => {
      console.log("Auction SSE connected:", id);

      // 首次連線和斷線重連後，同步最新資料
      void queryClient.invalidateQueries({ queryKey });
    };

    const handleAuctionChange = (event: Event) => {
      void queryClient.invalidateQueries({ queryKey });
      if (event.type === "auction.completed" || event.type === "auction.expired") {
        window.dispatchEvent(new Event("wallet:updated"));
      }
    };
    for (const name of ["auction.bid.updated", "auction.completed", "auction.expired"]) {
      eventSource.addEventListener(name, handleAuctionChange);
    }

    eventSource.onerror = () => {
      console.warn("Auction SSE connection interrupted");
    };

    return () => {
      eventSource.close();
    };
  }, [id, queryClient]);

  useEffect(() => {
    if (!pending || isSubmitting || retryAllowed) return;

    let timer: number | undefined;
    let checking = false;
    const lifetime = new AbortController();

    async function check() {
      if (checking || !navigator.onLine || lifetime.signal.aborted) return;
      window.clearTimeout(timer);
      checking = true;
      try {
        const response = await fetch(
          apiUrl(`${auctionPath}/bid-attempts/${pending!.requestId}`),
          {
            credentials: "include",
            cache: "no-store",
            signal: AbortSignal.any([lifetime.signal, AbortSignal.timeout(8000)]),
          },
        );
        if (!response.ok) throw new Error("Bid status unavailable");
        const result = (await response.json()) as BidAttempt;
        if (lifetime.signal.aborted) return;
        if (typeof result.can_retry !== "boolean" || typeof result.auction_status !== "string" ||
            (result.amount !== pending!.amount && result.amount !== null)) {
          throw new Error("Unexpected bid status");
        }

        if (result.auction_status === "completed") {
          setSettlement({ won: result.won, price: result.final_price });
        } else if (result.amount !== null) {
          setAcceptedBid(result.amount);
        } else if (result.can_retry && !rejectedBid.current) {
          setRetryAllowed(true);
          return;
        } else if (result.can_retry) {
          setBidError(rejectedBid.current);
        }

        try { sessionStorage.removeItem(storageKey); } catch { /* storage unavailable */ }
        setPending(null);
        void queryClient.invalidateQueries({ queryKey: ["auction", id] });
        window.dispatchEvent(new Event("wallet:updated"));
      } catch {
        if (!lifetime.signal.aborted) timer = window.setTimeout(check, 4000);
      } finally {
        checking = false;
      }
    }

    window.addEventListener("online", check);
    void check();
    return () => {
      lifetime.abort();
      window.clearTimeout(timer);
      window.removeEventListener("online", check);
    };
  }, [auctionPath, id, isSubmitting, pending, queryClient, retryAllowed, storageKey]);

  async function submitBid(bid: PendingBid) {
    bidInFlight.current = true;
    setIsSubmitting(true);
    setPending(bid);
    setRetryAllowed(false);
    setAcceptedBid(null);
    setBidError("");
    rejectedBid.current = "";
    try { sessionStorage.setItem(storageKey, JSON.stringify(bid)); } catch { /* storage unavailable */ }

    try {
      const response = await fetch(
        apiUrl(`${auctionPath}/bids`),
        {
          method: "POST",
          credentials: "include",
          signal: AbortSignal.timeout(12000),
          headers: {
            "Content-Type": "application/json",
          },
          body: JSON.stringify({
            bid_amount: bid.amount,
            raise_own_bid: bid.raiseOwnBid,
            request_id: bid.requestId,
          }),
        },
      );

      const result = (await response.json()) as {
        message?: string;
        error?: string;
      };

      if (response.ok && result.message === "bid placed successfully") {
        setAcceptedBid(bid.amount);
        try { sessionStorage.removeItem(storageKey); } catch { /* storage unavailable */ }
        setPending(null);
        window.dispatchEvent(new Event("wallet:updated"));
        await queryClient.invalidateQueries({ queryKey: ["auction", id] });
      } else if (response.status === 400 && result.error) {
        rejectedBid.current = result.error;
      }
    } catch {
      // The POST might have committed. Confirm its exact ID before offering a retry.
    } finally {
      bidInFlight.current = false;
      setIsSubmitting(false);
    }
  }

  function handlePlaceBid(amount: number, raiseOwnBid: boolean) {
    if (!userId || pending || bidInFlight.current) return;
    return submitBid({ requestId: crypto.randomUUID(), amount, raiseOwnBid });
  }

  const completed = auctionQuery.data?.listing.status === "completed";
  const outcome = settlement ?? (completed && auctionQuery.data ? {
    won: !!userId && auctionQuery.data.listing.highest_bidder_id === userId,
    price: auctionQuery.data.listing.current_price,
  } : null);

  if (auctionQuery.isPending) {
    return (
      <div className="min-h-screen bg-[#030b17] pt-24 text-center text-cyan-200">
        正在載入拍賣商品…
      </div>
    );
  }

  if (auctionQuery.isError && !auctionQuery.data) {
    return (
      <div role="alert" className="min-h-screen bg-[#030b17] pt-24 text-center text-red-300">
        {auctionQuery.error.message}
      </div>
    );
  }

  if (!auctionQuery.data) {
    return (
      <div className="min-h-screen bg-[#030b17] pt-24 text-center text-slate-200">
        找不到拍賣商品
      </div>
    );
  }

  return (
    <AuctionDetailView
      listing={auctionQuery.data.listing}
      bids={auctionQuery.data.bids}
      onBack={() => navigate({ to: "/Aution" })}
      onPlaceBid={handlePlaceBid}
      isSubmitting={isSubmitting}
      pendingBid={pending?.amount}
      onRetryBid={pending && retryAllowed && !outcome ? () => {
        if (!bidInFlight.current) void submitBid(pending);
      } : undefined}
      outcome={outcome}
      bidError={bidError}
      acceptedBid={acceptedBid}
      isLeading={!!userId && auctionQuery.data.listing.highest_bidder_id === userId}
    />
  );
}


export const Route = createFileRoute("/auctions/$id")({
  component: AuctionDetailRoute,
});
