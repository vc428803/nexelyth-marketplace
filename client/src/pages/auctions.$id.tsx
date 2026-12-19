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
  return <AuctionDetailPage key={id} id={id} />;
}

function AuctionDetailPage({ id }: { id: string }) {
  const navigate = useNavigate();
  const queryClient = useQueryClient();

  const [isSubmitting, setIsSubmitting] = useState(false);
  const [bidError, setBidError] = useState("");
  const [acceptedBid, setAcceptedBid] = useState<number | null>(null);
  const bidInFlight = useRef(false);
  const userId = useContext(AuthContext)?.userInfo?.id;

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

  // 呼叫 Go 後端提交出價
  async function handlePlaceBid(amount: number, raiseOwnBid: boolean) {
    if (bidInFlight.current) return;

    bidInFlight.current = true;
    setIsSubmitting(true);
    setBidError("");

    try {
      const response = await fetch(
        apiUrl(`/auctions/${encodeURIComponent(id)}/bids`),
        {
          method: "POST",
          credentials: "include",
          headers: {
            "Content-Type": "application/json",
          },
          body: JSON.stringify({
            bid_amount: amount,
            raise_own_bid: raiseOwnBid,
          }),
        },
      );

      const result = (await response.json()) as {
        message?: string;
        error?: string;
      };

      if (!response.ok) {
        throw new Error(
          result.error || `出價失敗 (${response.status})`,
        );
      }

      setAcceptedBid(amount);

      // 出價成功後同步錢包餘額
      window.dispatchEvent(new Event("wallet:updated"));
    } catch (err) {
      console.error("Place bid failed:", err);

      setBidError(
        err instanceof Error
          ? err.message
          : "出價失敗，請稍後再試",
      );
    } finally {
      // 重新取得伺服器狀態後才解除提交鎖定。
      try {
        await queryClient.invalidateQueries({ queryKey: ["auction", id] });
      } finally {
        bidInFlight.current = false;
        setIsSubmitting(false);
      }
    }
  }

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
      bidError={bidError}
      acceptedBid={acceptedBid}
      isLeading={!!userId && auctionQuery.data.listing.highest_bidder_id === userId}
    />
  );
}


export const Route = createFileRoute("/auctions/$id")({
  component: AuctionDetailRoute,
});
