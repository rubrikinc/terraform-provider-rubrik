# Using the ID.
data "rubrik_azure_rcv_archival_location" "location" {
  id = "db34f042-79ea-48b1-bab8-c40dfbf2ab82"
}

# Using the name.
data "rubrik_azure_rcv_archival_location" "location" {
  name = "my-rcv-archival-location"
}
