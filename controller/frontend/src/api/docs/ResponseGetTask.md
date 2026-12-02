# ResponseGetTask


## Properties

Name | Type | Description | Notes
------------ | ------------- | ------------- | -------------
**message** | **string** |  | [default to undefined]
**id** | **number** |  | [optional] [default to undefined]
**username** | **string** |  | [optional] [default to undefined]
**createTime** | **number** |  | [optional] [default to undefined]
**runner** | **string** | Runner that took the task; empty while the task is pending | [optional] [default to undefined]
**status** | **string** |  | [optional] [default to undefined]
**tests** | [**Array&lt;TestDetail&gt;**](TestDetail.md) |  | [optional] [default to undefined]
**nfPrList** | [**Array&lt;NfPr&gt;**](NfPr.md) |  | [optional] [default to undefined]

## Example

```typescript
import { ResponseGetTask } from './api';

const instance: ResponseGetTask = {
    message,
    id,
    username,
    createTime,
    runner,
    status,
    tests,
    nfPrList,
};
```

[[Back to Model list]](../README.md#documentation-for-models) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to README]](../README.md)
