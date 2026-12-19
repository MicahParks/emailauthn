import { useQueryClient } from "@tanstack/react-query";
import { useNavigate } from "react-router";
import { useAccount } from "~/dashboard/context";

export function useDepart() {
  const account = useAccount();
  const client = useQueryClient();
  const navigate = useNavigate();
  return async () => {
    await account.refetch();
    navigate("/dashboard");
    await client.invalidateQueries({ refetchType: "none" });
  };
}
