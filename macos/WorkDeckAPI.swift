import Foundation

struct WorkspaceAPI {
  let endpoint: URL
  func request(_ action: String, _ fields: [String: Any] = [:]) async throws -> Data {
    guard let token = endpoint.fragment, let url = URL(string: "/api", relativeTo: endpoint) else {
      throw URLError(.badURL)
    }
    var req = URLRequest(url: url)
    req.httpMethod = "POST"
    req.setValue("application/json", forHTTPHeaderField: "Content-Type")
    req.setValue(token, forHTTPHeaderField: "X-WorkDeck")
    req.httpBody = try JSONSerialization.data(
      withJSONObject: fields.merging(["action": action]) { _, new in new })
    let (data, response) = try await URLSession.shared.data(for: req)
    guard (response as? HTTPURLResponse)?.statusCode == 200 else {
      let reason = (try? JSONDecoder().decode([String: String].self, from: data))?["error"]
      throw NSError(
        domain: "WorkDeck", code: 1, userInfo: [NSLocalizedDescriptionKey: reason ?? "工作区连接失败"])
    }
    return data
  }
  func get<T: Decodable>(_ type: T.Type, _ action: String, _ fields: [String: Any] = [:])
    async throws -> T
  {
    let data = try await request(action, fields)
    return try await Task.detached(priority: .userInitiated) {
      try JSONDecoder().decode(type, from: data)
    }.value
  }
}
