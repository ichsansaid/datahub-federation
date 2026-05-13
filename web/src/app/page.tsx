import { Card } from "@components/ui/card";

export default function DashboardPage() {
  return (
    <div className="space-y-6">
      <h1 className="text-2xl font-bold text-gray-900">Dashboard</h1>
      <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-6">
        <Card title="Services">
          <p className="text-3xl font-bold text-blue-600">—</p>
          <p className="text-sm text-gray-500 mt-1">Registered API sources</p>
        </Card>
        <Card title="Tenants">
          <p className="text-3xl font-bold text-green-600">—</p>
          <p className="text-sm text-gray-500 mt-1">Active tenants</p>
        </Card>
        <Card title="Relations">
          <p className="text-3xl font-bold text-purple-600">—</p>
          <p className="text-sm text-gray-500 mt-1">Cross-service relations</p>
        </Card>
      </div>
    </div>
  );
}
